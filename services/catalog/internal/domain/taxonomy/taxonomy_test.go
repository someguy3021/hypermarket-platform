package taxonomy

import "testing"

func TestValidateRejectsWrongKinds(t *testing.T) {
	t.Parallel()

	numberDef := AttributeDef{Key: "tdp_w", Type: TypeNumber}
	if err := numberDef.Validate(NewStringValue("105")); err == nil {
		t.Fatal("string into number def: want error")
	}
	if err := numberDef.Validate(NewNumberValue(105)); err != nil {
		t.Fatalf("number into number def: %v", err)
	}
	boolDef := AttributeDef{Key: "non_slip", Type: TypeBool}
	if err := boolDef.Validate(NewNumberValue(1)); err == nil {
		t.Fatal("number into bool def: want error")
	}
	if err := boolDef.Validate(NewBoolValue(true)); err != nil {
		t.Fatalf("bool into bool def: %v", err)
	}
}

func TestValidateEnumWhitelist(t *testing.T) {
	t.Parallel()

	def := AttributeDef{Key: "socket", Type: TypeEnum, EnumValues: []string{"AM5", "LGA1700"}}
	if err := def.Validate(NewStringValue("AM5")); err != nil {
		t.Fatalf("allowed label: %v", err)
	}
	if err := def.Validate(NewStringValue("SPGA5")); err == nil {
		t.Fatal("unknown label: want error")
	}
	if err := def.Validate(NewNumberValue(1)); err == nil {
		t.Fatal("number into enum def: want error")
	}
}

func TestLabelRendersUnitsAndBooleans(t *testing.T) {
	t.Parallel()

	length := AttributeDef{Key: "length_cm", Type: TypeNumber, Unit: "см"}
	if got := length.Label(NewNumberValue(80)); got != "80 см" {
		t.Fatalf("number label: %q", got)
	}
	slip := AttributeDef{Key: "non_slip", Type: TypeBool}
	if got := slip.Label(NewBoolValue(true)); got != "да" {
		t.Fatalf("bool true label: %q", got)
	}
	if got := slip.Label(NewBoolValue(false)); got != "нет" {
		t.Fatalf("bool false label: %q", got)
	}
	enum := AttributeDef{Key: "material", Type: TypeEnum}
	if got := enum.Label(NewStringValue("ПВХ")); got != "ПВХ" {
		t.Fatalf("enum label: %q", got)
	}
}
