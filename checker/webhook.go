package checker

// WebhookCommentId explains a level that was re-derived because the change
// is in a webhook.
const WebhookCommentId = "webhook-comment"

// A webhook reverses the roles of an operation: the API provider sends the
// request and the subscriber's endpoint receives it and sends the response.
// So a webhook's request is judged the way a response is, and its responses
// the way a request is (#1160).
//
// webhookEffects holds the rules whose effect a webhook changes beyond the
// swap of sides: the request rules whose effect is unknown on the request
// side but known from the consumer's. Every other such rule keeps its
// effect, and TestWebhookEffectDecisions records why.
var webhookEffects = map[string]Effect{
	// A subscriber may rely on a required property or parameter the provider
	// sent; GuardOptional nullifies an optional one, which it could not.
	RequestPropertyRemovedId:          EffectWidens,
	RequestParameterRemovedId:         EffectWidens,
	RequestParameterPropertyRemovedId: EffectWidens,
}

// webhookRule returns rule as it applies to a change in a webhook: on the
// other side of the wire, and with its effect from webhookEffects if it has
// one there. That effect is the verdict outright, so the guards the rule
// declares to qualify its endpoint effect do not apply to it. A rule on
// neither side is unchanged. The readOnly and writeOnly transitions are left
// as they are: those keywords are relative to the API, which owns the data,
// not to the HTTP message (OpenAPI 3.1.1, "Validating readOnly and
// writeOnly"), so swapping the sides alone would get several of them wrong.
func webhookRule(rule BackwardCompatibilityRule) BackwardCompatibilityRule {
	if rule.Kind == KindMutability {
		return rule
	}
	rule.Direction = rule.Direction.Reversed()
	if effect, ok := webhookEffects[rule.Id]; ok {
		rule.Effect = effect
		rule.Guards = nil
	}
	return rule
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
		// the check's comment explains the endpoint's verdict, which this
		// reversed
		apiChange.Comment = ""
	}
	return reversed, apiChange
}
