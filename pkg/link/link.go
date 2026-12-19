// Package link tells which network interfaces are intermediate functional
// block (IFB) devices. Traffic is redirected to an IFB in order to shape it on
// ingress, so a CAKE instance attached to one handles incoming traffic.
package link

import "strings"

// Classifier reports whether a network interface is an IFB.
type Classifier interface {
	IsIFB(name string) bool
}

// NameClassifier recognises an IFB by the conventional prefix of its name, as
// in "ifb0" or "ifb4pppoe-wan".
type NameClassifier struct{}

// IsIFB implements Classifier.
func (NameClassifier) IsIFB(name string) bool {
	return strings.HasPrefix(name, "ifb")
}
