//go:build !linux

package link

// NewClassifier returns the best classifier available on this platform.
func NewClassifier() Classifier {
	return NameClassifier{}
}
