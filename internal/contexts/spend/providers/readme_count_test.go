package providers

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The README and the docs site state how many providers there are. The
// figure is the catalog's, rounded down to tens.
func TestReadmeStatesTheCatalogsProviderCount(t *testing.T) {
	readme, err := os.ReadFile("../../../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%d+ providers", len(All())/10*10)
	if !strings.Contains(string(readme), want) {
		t.Errorf("README.md does not say %q; the catalog has %d", want, len(All()))
	}
}
