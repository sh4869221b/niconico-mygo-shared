//go:build amd64 || arm64

package ui

// PrimeLabels offers a small cold batch to the same cache as Extent.
func (t TextLabels) PrimeLabels(labels []string, font Font) {
	if t.system != nil {
		t.system.PrimeLabels(labels, font.style())
	}
}
