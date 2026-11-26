package core

import (
	"reflect"
	"testing"
)

func TestRuntimeIdentityHasNoBindingGrantDimension(t *testing.T) {
	for _, kind := range []reflect.Type{reflect.TypeOf(Principal{}), reflect.TypeOf(ListOptions{})} {
		if _, exists := kind.FieldByName("AllowedBindingIDs"); exists {
			t.Fatalf("active policy type %s still carries retired Binding grants", kind.Name())
		}
	}
}
