package checker_test

import (
	"strings"
	"testing"

	"github.com/oasdiff/oasdiff/checker"
	"github.com/oasdiff/oasdiff/diff"
	"github.com/stretchr/testify/require"
)

// webhookPolarityChanges runs every check over the same operation declared
// as the endpoint POST /orders and as the webhook orderUpdated.
func webhookPolarityChanges(t *testing.T, opts ...checker.Option) checker.Changes {
	t.Helper()
	s1, err := open("../data/checker/webhook_polarity_base.yaml")
	require.NoError(t, err)
	s2, err := open("../data/checker/webhook_polarity_revision.yaml")
	require.NoError(t, err)
	d, osm, err := diff.GetWithOperationsSourcesMap(diff.NewConfig(), s1, s2)
	require.NoError(t, err)
	return checker.CheckBackwardCompatibilityUntilLevel(allChecksConfig(opts...), d, osm, checker.INFO)
}

// changeAt returns the change with the given id, path, and text fragment.
func changeAt(t *testing.T, changes checker.Changes, id, path, text string) checker.Change {
	t.Helper()
	l := checker.NewDefaultLocalizer()
	for _, c := range changes {
		if c.GetId() == id && c.GetPath() == path && strings.Contains(c.GetUncolorizedText(l), text) {
			return c
		}
	}
	require.Failf(t, "change not found", "%s at %s with %q", id, path, text)
	return nil
}

// A webhook's request is sent by the API and received by the subscriber, so
// it is judged as a response, and its responses as a request (#1160). The
// endpoint keeps the usual polarity.
func TestWebhookPolarity(t *testing.T) {
	changes := webhookPolarityChanges(t)
	for _, tc := range []struct {
		id, text          string
		endpoint, webhook checker.Level
	}{
		// sending a new required property breaks no subscriber
		{checker.NewRequiredRequestPropertyId, "`environment`", checker.ERR, checker.INFO},
		// a subscriber may rely on a required property, not an optional one
		{checker.RequestPropertyRemovedId, "`orderId`", checker.WARN, checker.ERR},
		{checker.RequestPropertyRemovedId, "`note`", checker.WARN, checker.INFO},
		// a subscriber may not handle the new value
		{checker.RequestPropertyEnumValueAddedId, "`refunded`", checker.INFO, checker.ERR},
		// readOnly marks a property the provider produces, so it is still sent
		{checker.RequestRequiredPropertyBecameReadOnlyCheckId, "`createdAt`", checker.WARN, checker.INFO},
		// parameters and their properties follow the same rule as body properties
		{checker.RequestParameterRemovedId, "`X-Signature`", checker.WARN, checker.ERR},
		{checker.RequestParameterRemovedId, "`X-Trace`", checker.WARN, checker.INFO},
		{checker.RequestParameterPropertyRemovedId, "`region`", checker.WARN, checker.ERR},
		{checker.RequestParameterPropertyRemovedId, "`zone`", checker.WARN, checker.INFO},
		// the subscriber produces the response, so requiring more of it breaks
		// subscribers
		{checker.ResponseRequiredPropertyAddedId, "`ackId`", checker.INFO, checker.ERR},
		// parameters are swapped too: a new required header is one more value
		// the API sends, which breaks no subscriber
		{checker.NewRequiredRequestParameterId, "`X-Request-Id`", checker.ERR, checker.INFO},
	} {
		require.Equal(t, tc.endpoint, changeAt(t, changes, tc.id, "/orders", tc.text).GetLevel(), "endpoint %s %s", tc.id, tc.text)
		require.Equal(t, tc.webhook, changeAt(t, changes, tc.id, "webhook:orderUpdated", tc.text).GetLevel(), "webhook %s %s", tc.id, tc.text)
	}
}

// The comment explains the reversed level; an optional removal also names
// the guard that lowered it.
func TestWebhookPolarityComment(t *testing.T) {
	changes := webhookPolarityChanges(t)
	l := checker.NewDefaultLocalizer()
	webhookComment := "The operation is a webhook: the API sends its request and the subscriber receives it, so the request is judged as a response and the responses as a request."

	require.Equal(t, webhookComment, changeAt(t, changes, checker.NewRequiredRequestPropertyId, "webhook:orderUpdated", "`environment`").GetComment(l))
	require.Equal(t, webhookComment+" The element was optional, so a consumer could not rely on it and its removal cannot break one.",
		changeAt(t, changes, checker.RequestPropertyRemovedId, "webhook:orderUpdated", "`note`").GetComment(l))

	// the endpoint is unchanged, the optional guard included
	require.Empty(t, changeAt(t, changes, checker.NewRequiredRequestPropertyId, "/orders", "`environment`").GetComment(l))
	require.Empty(t, changeAt(t, changes, checker.RequestPropertyRemovedId, "/orders", "`note`").GetComment(l))
}

// A level set with --severity-levels is the caller's, so a webhook keeps it.
func TestWebhookPolarityOverriddenLevel(t *testing.T) {
	changes := webhookPolarityChanges(t, checker.WithSeverityLevels(map[string]checker.Level{checker.NewRequiredRequestPropertyId: checker.WARN}))
	change := changeAt(t, changes, checker.NewRequiredRequestPropertyId, "webhook:orderUpdated", "`environment`")
	require.Equal(t, checker.WARN, change.GetLevel())
	require.Empty(t, change.GetComment(checker.NewDefaultLocalizer()))
}

// webhookGuardsChanges runs every check over webhook_guards_{base,revision},
// which declare each operation as an endpoint and as a webhook.
func webhookGuardsChanges(t *testing.T, opts ...checker.Option) checker.Changes {
	t.Helper()
	s1, err := open("../data/checker/webhook_guards_base.yaml")
	require.NoError(t, err)
	s2, err := open("../data/checker/webhook_guards_revision.yaml")
	require.NoError(t, err)
	d, osm, err := diff.GetWithOperationsSourcesMap(diff.NewConfig(), s1, s2)
	require.NoError(t, err)
	return checker.CheckBackwardCompatibilityUntilLevel(allChecksConfig(opts...), d, osm, checker.INFO)
}

// A property is required if any schema that applies to its object requires
// it, a sibling allOf branch included, so its removal from a webhook is not
// judged optional. The allOf disclaimer caps it at a warning, as it does on
// the endpoint.
func TestWebhookPolarityAllOfRequired(t *testing.T) {
	changes := webhookGuardsChanges(t)
	l := checker.NewDefaultLocalizer()
	for _, tc := range []struct {
		id, text string
		level    checker.Level
	}{
		{checker.RequestPropertyRemovedId, "`allOf[#/components/schemas/Order]/orderId`", checker.WARN},
		{checker.RequestPropertyRemovedId, "`allOf[#/components/schemas/Order]/note`", checker.INFO},
		{checker.RequestParameterPropertyRemovedId, "`allOf[#/components/schemas/Meta]/region`", checker.WARN},
		{checker.RequestParameterPropertyRemovedId, "`allOf[#/components/schemas/Meta]/zone`", checker.INFO},
	} {
		change := changeAt(t, changes, tc.id, "webhook:orderUpdated", tc.text)
		require.Equal(t, tc.level, change.GetLevel(), tc.text)
		require.Equal(t, tc.level == checker.INFO, strings.Contains(change.GetComment(l), "The element was optional"), tc.text)
	}
}

// A shared schema is reported once, through the reference the walk reaches
// first, but its property is required if any schema it is composed into
// requires it: Address is reported at billing, which sorts first and leaves
// line2 optional, while shipping requires it. A oneOf variant's own
// requirement says nothing about another variant: Post requires its value,
// which Courier's removed value does not make required. A variant below the
// declaration does: one of Parcel's variants still requires weight, which
// may now be of any type.
func TestWebhookPolarityRequiredAcrossCompositions(t *testing.T) {
	changes := webhookGuardsChanges(t)
	for _, tc := range []struct {
		text  string
		level checker.Level
	}{
		{"`billing/allOf[#/components/schemas/Address]/line2`", checker.WARN},
		{"`carrier/oneOf[#/components/schemas/Courier]/value`", checker.INFO},
		{"`parcel/weight`", checker.ERR},
	} {
		require.Equal(t, tc.level, changeAt(t, changes, checker.RequestPropertyRemovedId, "webhook:shipmentSent", tc.text).GetLevel(), tc.text)
	}
}

// readOnly and writeOnly are relative to the API, which owns the data, not to
// the HTTP message: the API never sends a writeOnly value, so it is absent
// from a webhook's request, and a subscriber does not send a readOnly one in
// its response. Their comments say so in a webhook, also where the guard
// lowered a level the swap did not change.
func TestWebhookPolarityVisibilityGuards(t *testing.T) {
	changes := webhookGuardsChanges(t)
	l := checker.NewDefaultLocalizer()
	webhookComment := "The operation is a webhook: the API sends its request and the subscriber receives it, so the request is judged as a response and the responses as a request."
	writeOnly := "The property is write-only: the API never sends its value, so it does not appear in a webhook request and this change cannot invalidate one."
	readOnly := "The property is read-only: its value is owned by the API, so a subscriber does not send it and this change cannot invalidate a webhook response."

	for _, tc := range []struct {
		id, text          string
		endpoint, webhook checker.Level
		comment           string
	}{
		{checker.RequestPropertyEnumValueAddedId, "`secret`", checker.INFO, checker.INFO, webhookComment + " " + writeOnly},
		{checker.ResponsePropertyEnumValueRemovedId, "`ack`", checker.INFO, checker.INFO, webhookComment + " " + readOnly},
		{checker.RequestPropertyTypeChangedId, "`pin`", checker.ERR, checker.INFO, writeOnly},
	} {
		require.Equal(t, tc.endpoint, changeAt(t, changes, tc.id, "/tokens", tc.text).GetLevel(), "endpoint %s", tc.text)
		change := changeAt(t, changes, tc.id, "webhook:tokenIssued", tc.text)
		require.Equal(t, tc.webhook, change.GetLevel(), "webhook %s", tc.text)
		require.Equal(t, tc.comment, change.GetComment(l), "webhook %s", tc.text)
	}
}

// The API owns the data, so a webhook's request is read out of it and its
// response written back to it: a required property becoming writeOnly is no
// longer sent to subscribers, one ceasing to be readOnly could already be
// sent, and a property of the subscriber's response becoming readOnly may be
// ignored or rejected. A comment naming an endpoint's sides is dropped.
func TestWebhookPolarityMutability(t *testing.T) {
	changes := webhookGuardsChanges(t)
	l := checker.NewDefaultLocalizer()
	for _, tc := range []struct {
		id, text          string
		endpoint, webhook checker.Level
	}{
		{checker.RequestRequiredPropertyBecameWriteOnlyCheckId, "`email`", checker.INFO, checker.ERR},
		{checker.RequestOptionalPropertyBecameNonReadOnlyCheckId, "`nickname`", checker.INFO, checker.INFO},
		{checker.RequestRequiredPropertyBecameNonReadOnly31Id, "`ssn`", checker.INFO, checker.INFO},
		{checker.ResponseRequiredPropertyBecameReadOnlyId, "`status`", checker.INFO, checker.WARN},
		{checker.ResponseRequiredPropertyBecameNonWriteOnlyId, "`code`", checker.INFO, checker.INFO},
		{checker.ResponseOptionalPropertyBecameReadOnlyId, "`note`", checker.INFO, checker.WARN},
	} {
		require.Equal(t, tc.endpoint, changeAt(t, changes, tc.id, "/profiles", tc.text).GetLevel(), "endpoint %s", tc.text)
		require.Equal(t, tc.webhook, changeAt(t, changes, tc.id, "webhook:profileUpdated", tc.text).GetLevel(), "webhook %s", tc.text)
	}

	require.Contains(t, changeAt(t, changes, checker.RequestRequiredPropertyBecameNonReadOnly31Id, "/profiles", "`ssn`").GetComment(l), "clients already send it")
	require.Empty(t, changeAt(t, changes, checker.RequestRequiredPropertyBecameNonReadOnly31Id, "webhook:profileUpdated", "`ssn`").GetComment(l))
}

// A level set with --severity-levels is the caller's, but a comment naming an
// endpoint's sides is still dropped from a webhook, and kept on the endpoint.
func TestWebhookPolarityMutabilityOverriddenLevel(t *testing.T) {
	changes := webhookGuardsChanges(t, checker.WithSeverityLevels(map[string]checker.Level{checker.RequestRequiredPropertyBecameNonReadOnly31Id: checker.WARN}))
	l := checker.NewDefaultLocalizer()

	webhook := changeAt(t, changes, checker.RequestRequiredPropertyBecameNonReadOnly31Id, "webhook:profileUpdated", "`ssn`")
	require.Equal(t, checker.WARN, webhook.GetLevel())
	require.Empty(t, webhook.GetComment(l))

	endpoint := changeAt(t, changes, checker.RequestRequiredPropertyBecameNonReadOnly31Id, "/profiles", "`ssn`")
	require.Equal(t, checker.WARN, endpoint.GetLevel())
	require.Contains(t, endpoint.GetComment(l), "clients already send it")
}
