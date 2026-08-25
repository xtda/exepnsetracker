package i18n

import "testing"

func TestTranslateEnglish(t *testing.T) {
	tests := map[string]string{"Resumen": "Overview", "10 jul 2026": "10 Jul 2026", "Nuevo precio para Harina": "New price for Harina", "Resumen · Dulce Control": "Overview · Dulce Control", "COP 1.234.567": "COP 1,234,567"}
	for input, want := range tests {
		if got := Translate("en", input); got != want {
			t.Errorf("Translate(%q) = %q, want %q", input, got, want)
		}
	}
	if got := Translate("es", "Resumen"); got != "Resumen" {
		t.Fatalf("Spanish changed: %q", got)
	}
}
