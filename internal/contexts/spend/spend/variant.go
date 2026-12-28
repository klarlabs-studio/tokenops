package spend

import "regexp"

// variantSuffix is what may follow a model's name and still name the same
// model: a context window ("[1m]"), a release date or revision, an alias
// ("-latest", "-preview"), a cloud's version tag (Bedrock "-v1:0", Vertex
// "@20241022") or Groq's serving name. Anything else is another model: a
// newer version ("-6" after "claude-opus-5") or another product
// ("-mini", "-audio-preview") has its own price or none.
var variantSuffix = regexp.MustCompile(`^(?:` +
	`\[[^\]]*\]` +
	`|-\d{8}|-\d{6}|-\d{4}-\d{2}-\d{2}|-\d{4}` +
	`|-(?:0[1-9]|1[0-2])-20\d{2}` +
	`|-00\d` +
	`|-preview(?:-\d{2}-\d{2})?` +
	`|-latest` +
	`|-v\d+(?::\d+)?` +
	`|@(?:\d{8}|default|latest)` +
	`|-versatile|-instant` +
	`)*$`)

// IsVariantSuffix reports whether rest, what follows a catalog model's
// name in a longer ID, leaves it the same model at the same price.
func IsVariantSuffix(rest string) bool { return variantSuffix.MatchString(rest) }
