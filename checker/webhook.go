package checker

// WebhookCommentId explains a level that was re-derived because the change
// is in a webhook.
const WebhookCommentId = "webhook-comment"

// webhookGuardCommentIds explains, for a change in a webhook, a guard whose
// endpoint comment names the side of the wire it applies to. readOnly and
// writeOnly are relative to the owning authority, the API, not to the HTTP
// message (OpenAPI 3.1.1, "Validating readOnly and writeOnly"): the API reads
// a webhook's request out to the subscriber and has the subscriber write the
// response back to it. So they apply on the swapped sides, where the endpoint
// comments, which name requests and responses, would read wrong.
var webhookGuardCommentIds = map[Guard]string{
	GuardReadOnly:  "read-only-webhook-comment",
	GuardWriteOnly: "write-only-webhook-comment",
}

// guardCommentId returns the comment that explains guard g for a change.
func guardCommentId(g Guard, inWebhook bool) string {
	if id, ok := webhookGuardCommentIds[g]; ok && inWebhook {
		return id
	}
	return commentId(string(g))
}

// A webhook reverses the roles of an operation: the API provider sends the
// request and the subscriber's endpoint receives it and sends the response.
// So a webhook's request is judged the way a response is, and its responses
// the way a request is (#1160).
//
// webhookEffects holds the rules whose effect a webhook changes beyond the
// swap of sides: the request rules whose effect is unknown on the request
// side but known from the consumer's, and the readOnly and writeOnly
// transitions, whose effects follow from who owns the data. The API owns it,
// so a webhook's request is read out of it and its response written back:
// writeOnly hides a property from the request and readOnly from the
// response, the reverse of an endpoint. Every other such rule keeps its
// effect, and TestWebhookEffectDecisions records why.
var webhookEffects = map[string]Effect{
	// A subscriber may rely on a required property or parameter the provider
	// sent; GuardOptional nullifies an optional one, which it could not.
	RequestPropertyRemovedId:          EffectWidens,
	RequestParameterRemovedId:         EffectWidens,
	RequestParameterPropertyRemovedId: EffectWidens,
	// readOnly marks a property the provider produces, so it still appears in
	// the payload the provider sends.
	RequestOptionalPropertyBecameReadOnlyCheckId: EffectNone,
	RequestRequiredPropertyBecameReadOnlyCheckId: EffectNone,
	// The API stops sending a required property a subscriber relied on, as
	// response-required-property-became-write-only.
	RequestRequiredPropertyBecameWriteOnlyCheckId: EffectWidens,
	// The API starts sending a required property, as
	// response-required-property-became-not-write-only.
	RequestRequiredPropertyBecameNonWriteOnlyCheckId: EffectNarrows,
	// The API could already send the property, as
	// response-optional-property-became-not-read-only.
	RequestOptionalPropertyBecameNonReadOnlyCheckId: EffectNone,
	// The API may ignore or reject a property a subscriber sends it, as
	// request-*-property-became-read-only.
	ResponseOptionalPropertyBecameReadOnlyId: EffectUnknown,
	ResponseRequiredPropertyBecameReadOnlyId: EffectUnknown,
	// A subscriber may send a writeOnly property to the API, so it must still
	// send a required one, as request-required-property-became-not-write-only.
	ResponseRequiredPropertyBecameNonWriteOnlyId: EffectNone,
}

// webhookRule returns rule as it applies to a change in a webhook: on the
// other side of the wire, and with its effect from webhookEffects if it has
// one there. That effect is the verdict outright, so the guards the rule
// declares to qualify its endpoint effect do not apply to it. A rule on
// neither side is unchanged.
func webhookRule(rule BackwardCompatibilityRule) BackwardCompatibilityRule {
	rule.Direction = rule.Direction.Reversed()
	if effect, ok := webhookEffects[rule.Id]; ok {
		rule.Effect = effect
		rule.Guards = nil
	}
	return rule
}

// webhookKeepsComment records, for each comment a check gives, whether it
// still holds in a webhook (true) or explains a verdict from an endpoint's
// sides, naming what the server returns or what clients send (false).
// TestWebhookCommentDecisions fails on a comment that is not listed.
var webhookKeepsComment = map[string]bool{
	PatternChangedCommentId:                      true,
	RequestParameterPropertyTypeChangedCommentId: true,
	ResponseHeaderTypeCompatibleCommentId:        true,
	WrappedInOneOfOriginalPreservedCommentId:     true,
	PrefixItemsChangedCommentId:                  true,
	TypeChangeLooselyTypedCommentId:              true,
	ComposedNullabilityOneOfCommentId:            true,
	ComposedNullabilityUntypedBranchCommentId:    true,
	SecuritySchemeURLChangedCommentId:            true,
	SunsetDateChangedEarlierCommentId:            true,
	APISecurityInheritedCommentId:                true,
	APIGlobalSecurityNotInheritedCommentId:       true,

	commentId(RequestParameterRemovedId):               false,
	RequiredRequestPropertyWithDefaultCommentId:        false,
	commentId(ResponseMediaTypeEnumValueAddedId):       false,
	commentId(ResponseMediaTypeBecameNotEnumId):        false,
	RequestPropertyBecameReadOnlyCommentId:             false,
	PatternAddedCommentId:                              false,
	RequestParameterTypeFormExplodeArrayCommentId:      false,
	ResponseMediaTypeNameChangedCommentId:              false,
	commentId(ResponsePropertyEnumValueAddedId):        false,
	commentId(ResponsePropertyBecameNotEnumId):         false,
	RequiredInRequestsCommentId:                        false,
	commentId(RequestBodyMultipleOfGeneralizedId):      false,
	commentId(RequestPropertyMultipleOfGeneralizedId):  false,
	commentId(ResponseBodyMultipleOfSpecializedId):     false,
	commentId(ResponsePropertyMultipleOfSpecializedId): false,
	ResponsePropertySchemaBecameFalseCommentId:         false,
	boundSetComment: false,
}

// reverseByWebhook sets the level of a change in a webhook to what the
// severity law derives for webhookRule, and returns that rule for the later
// location steps to judge the change by. The flag is set only if that changed
// the level, and GetComment then explains it.
func reverseByWebhook(rule BackwardCompatibilityRule, apiChange ApiChange) (BackwardCompatibilityRule, ApiChange) {
	reversed := webhookRule(rule)
	level := reversed.DerivedLevel()
	apiChange.webhook = level != rule.DerivedLevel()
	if apiChange.webhook {
		apiChange.Level = level
		// even a comment webhookKeepsComment keeps explains the endpoint's
		// verdict, which this reversed
		apiChange.Comment = ""
	}
	return reversed, apiChange
}

// withoutEndpointComment drops the check's comment from a change in a webhook
// if it names an endpoint's sides (see webhookKeepsComment). That is a fact
// about the comment, not the level, so it holds for a level set with
// --severity-levels too.
func withoutEndpointComment(apiChange ApiChange) ApiChange {
	if !webhookKeepsComment[apiChange.Comment] {
		apiChange.Comment = ""
	}
	return apiChange
}
