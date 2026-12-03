package checker

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// webhookKeepsEffect records, for each rule a webhook needs a decision on
// (see needsWebhookDecision), why a webhook keeps its effect. With
// webhookEffects it covers every such rule, so a new one needs a decision
// here before it ships.
var webhookKeepsEffect = map[string]string{
	RequestParameterPatternChangedId:        "a changed pattern may accept or reject old values; response-property-pattern-changed is a warning too",
	RequestPropertyPatternChangedId:         "same as request-parameter-pattern-changed",
	RequestParameterPropertyTypeChangedId:   "the warning comes from the ways a parameter object can be serialized, which do not depend on the side",
	RequestPropertyRemovedWithDeprecationId: "the deprecation was honored (sanctioned guard), as for response-required-property-removed-with-deprecation",
	RequestBodyWrappedInOneOfOriginalPreservedId: "whether the alternatives overlap is unknown on either side; " +
		"response-body-wrapped-in-one-of-original-preserved is a warning too",
	RequestBodyPrefixItemsAddedId:       "the response-side prefixItems rules are warnings too",
	RequestBodyPrefixItemsRemovedId:     "the response-side prefixItems rules are warnings too",
	RequestPropertyPrefixItemsAddedId:   "the response-side prefixItems rules are warnings too",
	RequestPropertyPrefixItemsRemovedId: "the response-side prefixItems rules are warnings too",
}

// needsWebhookDecision reports whether a webhook's swap of sides alone does
// not decide the rule's level: a request rule whose effect is unknown is a
// warning on either side. The readOnly and writeOnly transitions are decided
// in TestWebhookMutabilityLevels instead.
func needsWebhookDecision(rule BackwardCompatibilityRule) bool {
	return rule.Direction == DirectionRequest && rule.Effect == EffectUnknown
}

func TestWebhookEffectDecisions(t *testing.T) {
	for _, rule := range GetAllRules() {
		if !needsWebhookDecision(rule) {
			continue
		}
		_, changed := webhookEffects[rule.Id]
		_, kept := webhookKeepsEffect[rule.Id]
		require.True(t, changed != kept, "%s: decide whether a webhook changes its effect, in webhookEffects or webhookKeepsEffect", rule.Id)
	}
	for id := range webhookEffects {
		rule := ruleById()[id]
		require.True(t, needsWebhookDecision(rule) || rule.Kind == KindMutability, "%s: webhookEffects is for the rules needsWebhookDecision names and the readOnly and writeOnly transitions", id)
	}
	for id := range webhookKeepsEffect {
		require.True(t, needsWebhookDecision(ruleById()[id]), "%s: stale webhookKeepsEffect entry", id)
	}
}

// The API owns the data, so in a webhook writeOnly hides a property from the
// request the API sends and readOnly from the response a subscriber sends
// back, and each transition is judged by what it does to the subscriber.
func TestWebhookMutabilityLevels(t *testing.T) {
	levels := map[string]struct {
		level  Level
		reason string
	}{
		RequestOptionalPropertyBecameNonWriteOnlyCheckId: {INFO, "the API may now send an optional property, as response-optional-property-became-not-write-only"},
		RequestOptionalPropertyBecameWriteOnlyCheckId:    {INFO, "the API stops sending an optional property a subscriber could not rely on, as response-optional-property-became-write-only"},
		RequestOptionalPropertyBecameReadOnlyCheckId:     {INFO, "readOnly marks a property the API produces, so it still sends it"},
		RequestOptionalPropertyBecameNonReadOnlyCheckId:  {INFO, "the API could already send the property, as response-optional-property-became-not-read-only"},
		RequestRequiredPropertyBecameNonWriteOnlyCheckId: {INFO, "the API starts sending a required property, as response-required-property-became-not-write-only"},
		RequestRequiredPropertyBecameWriteOnlyCheckId:    {ERR, "the API stops sending a required property a subscriber relied on, as response-required-property-became-write-only"},
		RequestRequiredPropertyBecameReadOnlyCheckId:     {INFO, "readOnly marks a property the API produces, so it still sends it"},
		RequestRequiredPropertyBecameNonReadOnlyCheckId:  {INFO, "the API already sent the property; judged as a response, narrowing is info"},
		RequestRequiredPropertyBecameNonReadOnly31Id:     {INFO, "the API already sent the property; judged as a response, narrowing is info"},
		ResponseOptionalPropertyBecameNonWriteOnlyId:     {INFO, "a subscriber may send the property to the API either way"},
		ResponseOptionalPropertyBecameWriteOnlyId:        {INFO, "a subscriber may send the property to the API either way"},
		ResponseOptionalPropertyBecameReadOnlyId:         {WARN, "the API may ignore or reject a property a subscriber sends it, as request-optional-property-became-read-only"},
		ResponseOptionalPropertyBecameNonReadOnlyId:      {INFO, "a subscriber may now send the property; judged as a request, widening is info"},
		ResponseRequiredPropertyBecameNonWriteOnlyId:     {INFO, "a subscriber may send a writeOnly property to the API, so it already sent a required one, as request-required-property-became-not-write-only"},
		ResponseRequiredPropertyBecameWriteOnlyId:        {INFO, "a subscriber may still send a writeOnly property; judged as a request, widening is info"},
		ResponseRequiredPropertyBecameReadOnlyId:         {WARN, "the API may ignore or reject a property a subscriber sends it, as request-required-property-became-read-only"},
		ResponseRequiredPropertyBecameNonReadOnlyId: {INFO, "webhooks need OpenAPI 3.1, where required already applied to the readOnly property " +
			"in what the subscriber sends, so it already sent it"},
	}
	for _, rule := range GetAllRules() {
		if rule.Kind != KindMutability || rule.Direction == DirectionNone {
			continue
		}
		want, ok := levels[rule.Id]
		require.True(t, ok, "%s: add its webhook level and why", rule.Id)
		require.Equal(t, want.level, webhookRule(rule).DerivedLevel(), "%s: %s", rule.Id, want.reason)
	}
}

// Every comment a check gives is decided: kept in a webhook, or dropped as
// naming an endpoint's sides. The comments the checker adds itself, for the
// guards observed on a change, disclaimers, negation, and webhooks, are not
// the checks'.
func TestWebhookCommentDecisions(t *testing.T) {
	own := []string{WebhookCommentId, NegatedCommentId}
	for _, g := range []Guard{GuardReadOnly, GuardWriteOnly, GuardOptional} {
		own = append(own, commentId(string(g)))
	}
	for _, id := range webhookGuardCommentIds {
		own = append(own, id)
	}
	unnamed := Disclaimer(0).String()
	for d := Disclaimer(1); d.String() != unnamed; d++ {
		own = append(own, commentId(d.String()))
	}

	messages, err := os.ReadFile("localizations_src/en/messages.yaml")
	require.NoError(t, err)
	var ids []string
	for _, m := range regexp.MustCompile(`(?m)^([a-z0-9-]+-comment):`).FindAllStringSubmatch(string(messages), -1) {
		if !slices.Contains(own, m[1]) {
			ids = append(ids, m[1])
		}
	}
	for _, id := range ids {
		_, ok := webhookKeepsComment[id]
		require.True(t, ok, "%s: decide in webhookKeepsComment whether a webhook keeps it", id)
	}
	for id := range webhookKeepsComment {
		require.Contains(t, ids, id, "stale webhookKeepsComment entry")
	}
}

func TestWebhookRuleKeepsUnsidedRules(t *testing.T) {
	rule := ruleById()[WebhookRemovedId]
	require.Equal(t, rule.Rule, webhookRule(rule).Rule)
}
