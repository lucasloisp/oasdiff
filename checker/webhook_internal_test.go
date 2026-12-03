package checker

import (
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
// warning on either side. The readOnly and writeOnly transitions keep their
// endpoint level in a webhook, so they need no decision yet.
func needsWebhookDecision(rule BackwardCompatibilityRule) bool {
	return rule.Direction == DirectionRequest && rule.Effect == EffectUnknown && rule.Kind != KindMutability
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
		require.True(t, needsWebhookDecision(ruleById()[id]), "%s: webhookEffects is for the rules needsWebhookDecision names", id)
	}
	for id := range webhookKeepsEffect {
		require.True(t, needsWebhookDecision(ruleById()[id]), "%s: stale webhookKeepsEffect entry", id)
	}
}

func TestWebhookRuleKeepsUnsidedRules(t *testing.T) {
	rule := ruleById()[WebhookRemovedId]
	require.Equal(t, rule.Rule, webhookRule(rule).Rule)
}
