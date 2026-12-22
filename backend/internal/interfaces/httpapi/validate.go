package httpapi

import (
	"errors"
	"reflect"

	"github.com/go-playground/validator/v10"
)

// inputValidator checks the `validate` tags of request bodies. A field that
// breaks its rule is answered with the text of its `message` tag.
type inputValidator struct {
	validate *validator.Validate
}

func newInputValidator() *inputValidator {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Makes FieldError.Field return the message instead of the field name.
	v.RegisterTagNameFunc(func(f reflect.StructField) string { return f.Tag.Get("message") })
	return &inputValidator{validate: v}
}

// Validate implements echo.Validator.
func (v *inputValidator) Validate(input any) error {
	err := v.validate.Struct(input)
	var invalid validator.ValidationErrors
	if errors.As(err, &invalid) {
		return badRequest(invalid[0].Field())
	}
	return err
}
