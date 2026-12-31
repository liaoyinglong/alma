//go:build alma_lite

package turns

import "testing"

func TestCompiledLitePresentationCatalogOmitted(t *testing.T) {
	if _, ok := presentationRun("PresentationListDesigns", nil); ok {
		t.Fatal("Lite catalog executed")
	}
	if _, ok := presentationValidateRun(".", nil); ok {
		t.Fatal("Lite validator executed")
	}
}
