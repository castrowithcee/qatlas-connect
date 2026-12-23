package googlecloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// --- objects.copy ---

type objectsCopyArguments struct {
	SourceBucket      string `json:"source_bucket"`
	SourceObject      string `json:"source_object"`
	SourceGeneration  string `json:"source_generation"`
	DestinationBucket string `json:"destination_bucket"`
	DestinationObject string `json:"destination_object"`
	writeGuardsArguments
	objectHoldsArguments
	IfMetagenerationMatch          string                      `json:"if_metageneration_match"`
	IfSourceGenerationNotMatch     string                      `json:"if_source_generation_not_match"`
	IfSourceMetagenerationMatch    string                      `json:"if_source_metageneration_match"`
	IfSourceMetagenerationNotMatch string                      `json:"if_source_metageneration_not_match"`
	DestinationMetadata            *objectWriteFieldsArguments `json:"destination_metadata"`
	DestinationKMSKeyName          string                      `json:"destination_kms_key_name"`
	DestinationPredefinedACL       string                      `json:"destination_predefined_acl"`
	IfGenerationMatch              string                      `json:"if_generation_match"`
	IfSourceGenerationMatch        string                      `json:"if_source_generation_match"`
	Overwrite                      bool                        `json:"overwrite"`
	UserProject                    string                      `json:"user_project"`
}

func (a objectsCopyArguments) class() string {
	if a.DestinationMetadata != nil {
		return a.DestinationMetadata.StorageClass
	}
	return ""
}

func (a objectsCopyArguments) check() error {
	for _, check := range []error{checkBucket(a.SourceBucket), checkBucket(a.DestinationBucket),
		checkWriteName("source_object", a.SourceObject), checkWriteName("destination_object", a.DestinationObject),
		checkNumberArgument("source_generation", a.SourceGeneration),
		checkNumberArgument("if_source_generation_match", a.IfSourceGenerationMatch),
		checkNumberArgument("if_metageneration_match", a.IfMetagenerationMatch),
		checkNumberArgument("if_source_generation_not_match", a.IfSourceGenerationNotMatch),
		checkNumberArgument("if_source_metageneration_match", a.IfSourceMetagenerationMatch),
		checkNumberArgument("if_source_metageneration_not_match", a.IfSourceMetagenerationNotMatch),
		a.writeGuardsArguments.check(),
		checkWriteACL("destination_predefined_acl", a.DestinationPredefinedACL),
		checkWriteKMS("destination_kms_key_name", a.DestinationKMSKeyName)} {
		if check != nil {
			return check
		}
	}
	if a.DestinationMetadata != nil {
		if err := a.DestinationMetadata.check("destination_metadata."); err != nil {
			return err
		}
	}
	if _, err := overwriteGeneration(a.Overwrite, a.IfGenerationMatch); err != nil {
		return err
	}
	return fitConfirmation(a.summary())
}

func (a objectsCopyArguments) summary() string {
	source := "object " + quoted(a.SourceObject)
	if a.SourceGeneration != "" {
		source += " (generation " + a.SourceGeneration + ")"
	}
	out := "Copy " + source + " of bucket " + quoted(a.SourceBucket) + " to object " + quoted(a.DestinationObject) +
		" in bucket " + quoted(a.DestinationBucket) + " (size of the source object; " + a.kept() + "); " +
		overwriteNote(a.Overwrite) + a.objectHoldsArguments.note()
	if a.DestinationPredefinedACL != "" {
		out += "; predefined ACL " + a.DestinationPredefinedACL
	}
	return out
}

func objectsCopySummary(raw json.RawMessage) string {
	var a objectsCopyArguments
	if json.Unmarshal(raw, &a) != nil {
		return ""
	}
	return a.summary()
}

var objectsCopyRisk = func() capability.Risk {
	risk := storageChangeRisk(capability.EffectCreate)
	risk.DataSensitivity = contentSensitivity
	return risk
}()

var objectsCopy = capability.Descriptor{
	ID: objectsCopyID, Version: 1, Title: "Copy a Cloud Storage object",
	Description: "Copy one object to another name, in the same bucket or another (objects.copy): optionally a " +
		"specific source generation, with new metadata for the copy (destination_metadata, from a fixed list of " +
		"fields), a Cloud KMS key, and a predefined ACL. Source and destination bucket must each belong to a " +
		"project in the targets: Qatlas proves both, one after the other, before the copy is sent. Nothing is " +
		"overwritten unless overwrite is true: otherwise the call sets ifGenerationMatch=0 and Google refuses " +
		"with 412 when the destination exists. The size of the copy is that of the source, which the " +
		"confirmation cannot show. The result is the new object, not its content." + objectWriteTail,
	Tags: []string{"google", "cloud", "storage", "objects", "copy", "create"}, Risk: objectsCopyRisk,
	Provider: Provider,
	InputSchema: json.RawMessage(`{"type":"object","properties":{"source_bucket":` + bucketProp() +
		`,"source_object":{"type":"string","minLength":1,"maxLength":1024},"source_generation":` + writeGenerationOne +
		`,"destination_bucket":` + bucketProp() + `,"destination_object":{"type":"string","minLength":1,` +
		`"maxLength":1024},"destination_metadata":{"type":"object","properties":{` + objectFieldProps("", true) +
		`},"additionalProperties":false},"destination_kms_key_name":` + writeKMSProp +
		`,"destination_predefined_acl":` + writeACLProp + `,"if_generation_match":` + writeGenerationOne +
		`,"if_source_generation_match":` + writeGenerationOne + `,"if_metageneration_match":` +
		writeGenerationOne + `,"if_source_generation_not_match":` + writeGenerationOne +
		`,"if_source_metageneration_match":` + writeGenerationOne + `,"if_source_metageneration_not_match":` +
		writeGenerationOne + `,` + writeGuardProps + `,"overwrite":` + writeOverwriteProp + `,` +
		objectHoldProps + `,` + storageUserProjectProp + `},"required":["source_bucket","source_object","destination_bucket",` +
		`"destination_object"],"additionalProperties":false}`),
	OutputSchema: json.RawMessage(objectSchema),
	Arguments: []capability.Argument{
		{Name: "source_bucket", Required: true, Description: "Bucket of the object to copy; never a path or URL"},
		{Name: "source_object", Required: true, Description: "Name of the object to copy, at most 1024 bytes"},
		{Name: "source_generation", Description: "Generation of the source object to copy, a decimal number; the " +
			"live version when omitted"},
		{Name: "destination_bucket", Required: true, Description: "Bucket the copy goes to; never a path or URL"},
		{Name: "destination_object", Required: true, Description: "Name of the copy, at most 1024 bytes of UTF-8 " +
			"without control or format characters. It is part of the confirmation, so a name that does not fit " +
			"is refused"},
		{Name: "destination_metadata", Description: "New metadata of the copy as an object with the members " +
			"content_type, cache_control, content_disposition, content_encoding, content_language, metadata, " +
			"contexts, custom_time, and storage_class (each as in objects.insert); without it the copy keeps the metadata " +
			"of the source"},
		{Name: "destination_kms_key_name", Description: writeKMSArgument.Description},
		{Name: "destination_predefined_acl", Description: writeACLArgument.Description},
		writeIfGenerationArgument,
		{Name: "if_source_generation_match", Description: "Only copy if the generation of the source object is " +
			"this decimal number"},
		writeIfMetagenerationArgument,
		{Name: "if_source_generation_not_match", Description: "Only copy if the generation of the source object is " +
			"not this decimal number"},
		{Name: "if_source_metageneration_match", Description: "Only copy if the metageneration of the source " +
			"object is this decimal number"},
		{Name: "if_source_metageneration_not_match", Description: "Only copy if the metageneration of the source " +
			"object is not this decimal number"},
		writeProjectionArgument, writeIfGenerationNotMatchArgument, writeIfMetagenerationNotMatchArgument,
		writeOverwriteArgument, writeTemporaryHoldArgument, writeEventBasedHoldArgument, storageUserProjectArgument},
	Fields: objectWriteFields,
	Examples: []capability.Example{{
		Description: "Copy an object into another bucket",
		Arguments: json.RawMessage(`{"source_bucket":"example-bucket","source_object":"a.txt",` +
			`"destination_bucket":"archive-bucket","destination_object":"2026/a.txt"}`),
	}},
}

func bucketProp() string {
	return `{"type":"string","minLength":3,"maxLength":63,"pattern":"^[a-z0-9][a-z0-9._-]{1,61}[a-z0-9]$"}`
}

func copyPath(a objectsCopyArguments) string {
	return objectPath(a.SourceBucket, a.SourceObject) + "/copyTo/b/" + url.PathEscape(a.DestinationBucket) + "/o/" +
		url.PathEscape(a.DestinationObject)
}

func handleObjectsCopy(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor, raw json.RawMessage) (any, error) {
	const op = "copy object"
	var a objectsCopyArguments
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, failure(op, "the validated arguments could not be read")
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	generation, _ := overwriteGeneration(a.Overwrite, a.IfGenerationMatch)
	s, err := openStorage(ctx, op, objectsCopyID, []namedProject{{"user_project", a.UserProject}}, resolved,
		secrets, red)
	if err != nil {
		return nil, err
	}
	// Both buckets are bound by their own reading before the copy is sent; change binds the destination.
	if a.SourceBucket != a.DestinationBucket {
		if err := s.bindBucket(ctx, objectsCopyID, a.SourceBucket, a.UserProject); err != nil {
			return nil, err
		}
	}
	query := url.Values{}
	setQueryValues(query, mergeValues(map[string]string{"sourceGeneration": a.SourceGeneration,
		"destinationKmsKeyName": a.DestinationKMSKeyName, "destinationPredefinedAcl": a.DestinationPredefinedACL,
		"ifGenerationMatch": generation, "ifSourceGenerationMatch": a.IfSourceGenerationMatch,
		"ifMetagenerationMatch": a.IfMetagenerationMatch, "ifSourceGenerationNotMatch": a.IfSourceGenerationNotMatch,
		"ifSourceMetagenerationMatch":    a.IfSourceMetagenerationMatch,
		"ifSourceMetagenerationNotMatch": a.IfSourceMetagenerationNotMatch}, a.writeGuardsArguments.values()))
	payload, err := s.copyBody(ctx, op, a, query)
	if err != nil {
		return nil, err
	}
	var wire json.RawMessage
	if err := s.change(ctx, storageChange{op: op, tool: objectsCopyID, method: http.MethodPost, path: copyPath(a),
		bucket: a.DestinationBucket, userProject: a.UserProject, query: query, payload: payload}, &wire); err != nil {
		return nil, err
	}
	return writtenObject(op, wire, a.DestinationBucket, a.DestinationObject)
}

// kept says in the confirmation what the copy takes over.
func (a objectsCopyArguments) kept() string {
	if a.fromSource() {
		return "metadata and storage class: those of the source object, sent with the hold"
	}
	return classNote(a.class(), "no storage class given, so Google applies its default")
}

// fromSource says that a hold is named without new metadata. The hold makes the request body non-empty, and
// Google then applies only the body to the copy, so the metadata of the source has to be part of it.
func (a objectsCopyArguments) fromSource() bool {
	return a.named() && (a.DestinationMetadata == nil || len(a.DestinationMetadata.body()) == 0)
}

// copiedMembers are the members of the source that a copy without a request body would keep or, for the storage
// class, that have to be named to stay. Contexts are kept by Google even with a body; ACL and retention are not
// taken over.
var copiedMembers = []string{"contentType", "cacheControl", "contentDisposition", "contentEncoding",
	"contentLanguage", "customTime", "metadata", "storageClass"}

// copyBody builds the request body of a copy, nil without one. Where the metadata of the source is needed it
// reads the source once, from a bound bucket, and pins the copy in query to the generation and
// metageneration it read, so the copy never carries the metadata of another state.
func (s *storageSession) copyBody(ctx context.Context, op string, a objectsCopyArguments, query url.Values) ([]byte,
	error) {
	body := map[string]any{}
	if a.DestinationMetadata != nil {
		body = a.DestinationMetadata.body()
	}
	if a.fromSource() {
		source, err := s.readCopySource(ctx, op, a)
		if err != nil {
			return nil, err
		}
		for _, member := range copiedMembers {
			if value, has := source[member]; has {
				body[member] = value
			}
		}
		for name, member := range map[string]string{"sourceGeneration": "generation",
			"ifSourceMetagenerationMatch": "metageneration"} {
			var number string
			if json.Unmarshal(source[member], &number) != nil || number == "" {
				return nil, provider.InvalidResponse(op, subject+" returned an invalid response")
			}
			if query.Get(name) == "" {
				query.Set(name, number)
			}
		}
	}
	a.objectHoldsArguments.apply(body)
	if len(body) == 0 {
		return nil, nil
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, failure(op, "the request could not be built")
	}
	return payload, nil
}

func (s *storageSession) readCopySource(ctx context.Context, op string, a objectsCopyArguments) (
	map[string]json.RawMessage, error) {
	// The handler has bound a source bucket that differs from the destination.
	if a.SourceBucket == a.DestinationBucket {
		if err := s.bindBucket(ctx, objectsCopyID, a.SourceBucket, a.UserProject); err != nil {
			return nil, err
		}
	}
	query := storageQuery(a.UserProject)
	setQueryValues(query, map[string]string{"generation": a.SourceGeneration})
	var source map[string]json.RawMessage
	if err := s.c.get(ctx, op, objectsCopyID, serviceStorage, objectPath(a.SourceBucket, a.SourceObject), query,
		&source); err != nil {
		return nil, err
	}
	var name, bucket string
	if json.Unmarshal(source["name"], &name) != nil || json.Unmarshal(source["bucket"], &bucket) != nil ||
		name != a.SourceObject || bucket != a.SourceBucket {
		return nil, provider.InvalidResponse(op, subject+" returned an invalid response")
	}
	return source, nil
}
