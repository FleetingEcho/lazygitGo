// Package docs holds the long guide, which the app's AI chat looks things up in.
package docs

import _ "embed"

//go:embed guide.md
var Guide string
