# Customizing Severity Levels
Oasdiff allows you to change the default severity levels according to your needs.  
For example, the default severity level of the `api-security-scope-removed` check is `INFO`. You can verify this by running `oasdiff checks changelog`.  
To change the `api-security-scope-removed` check's severity level to `ERR` use the following command:
```
oasdiff changelog data/checker/api_security_updated_base.yaml data/checker/api_security_updated_revision.yaml --severity-levels oasdiff-levels.txt
```
Where the file `oasdiff-levels.txt` contains a single line:
```
api-security-scope-removed    err
```

Checks can be customized with the following levels:
| Custom Level  | Check Status |
| ------------- | ------------- |
| err  | Enabled with level ERR |
| warn  | Enabled with level WARN |
| info  | Enabled with level INFO |
| none  | Disabled  |

## When oasdiff reports a change at another level than its check's
The level that `oasdiff checks changelog` lists for a check is its default. Oasdiff may report a specific change at another level, and the comment on the change says why. The conditions a check recognizes are its [guards](CHECKS.md#categorization).

A change in a webhook is judged from the subscriber's side. The API sends a webhook's request and the subscriber's endpoint receives it, so oasdiff derives the level of a change to the request as it would for a response, and of a change to the webhook's responses as it would for a request. A new required property in a webhook payload is reported as info, and removing a required one as an error; removing an optional property or parameter is info, since subscribers could not rely on it. A property counts as required if a schema that constrains the instances its declaration applies to requires it: a sibling `allOf` branch, or a `oneOf` or `anyOf` variant below the declaration. A requirement in a sibling variant of the one declaring the property does not count, since it applies to other instances. `readOnly` and `writeOnly` follow the API rather than the HTTP message, as OpenAPI 3.1 defines them relative to the owner of the data: a `writeOnly` property is absent from a webhook's request, since the API never sends its value, and a `readOnly` one from the subscriber's response. So a required webhook payload property becoming `writeOnly` is an error, since subscribers stop receiving it, and a property of the subscriber's response becoming `readOnly` is a warning, since the API may ignore or reject it.

A level you set with `--severity-levels` is always reported as is.
