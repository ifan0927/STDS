package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"

	"stds/backend/internal/leasing/domain"
	platform "stds/backend/internal/platform/domain"
)

// Only a rejected createParty body needs a second pass. The middleware
// restores the body but normally stops at the first schema violation.
func partyRequestErrors(r *http.Request, err error) platform.Errors {
	var req *openapi3filter.RequestError
	if !errors.As(err, &req) || req.RequestBody == nil || r.Method != http.MethodPost || req.Input.Route.Path != "/parties" {
		return nil
	}
	var body map[string]any
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if decoder.Decode(&body) != nil || body == nil {
		return nil
	}
	schema := req.RequestBody.Content["application/json"].Schema.Value
	var failures openapi3.MultiError
	if !errors.As(schema.VisitJSON(body, openapi3.VisitAsRequest(), openapi3.MultiErrors()), &failures) {
		return nil
	}

	var errs platform.Errors
	hasBodyError := false
	seen := make(map[string]bool)
	for _, failure := range failures {
		var e *openapi3.SchemaError
		var path []string
		if errors.As(failure, &e) {
			path = e.JSONPointer()
		}
		if len(path) == 0 {
			hasBodyError = true
			continue
		}
		field := path[0]
		if field == "phones" && len(path) == 2 {
			field += "[" + path[1] + "]"
		}
		if !seen[field] {
			errs = append(errs, platform.AtField(platform.ErrInvalidRequest, field))
			seen[field] = true
		}
	}
	// As for facilities, the schema leaves whitespace-only names to
	// the domain. Report those even when another field failed first.
	if name, ok := body["name"].(string); ok && !seen["name"] {
		if _, nameErr := domain.ValidatePartyName(name); nameErr != nil {
			errs = append(errs, nameErr)
		}
	}
	// Put the single body error first so ProblemFrom uses it as the
	// top-level code while keeping named errors in the field list.
	if hasBodyError {
		return append(platform.Errors{platform.New(platform.ErrInvalidRequest)}, errs...)
	}
	return errs
}
