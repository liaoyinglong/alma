//go:build alma_lite

package turns

import "github.com/yetone/alma/server-go/ai/jsjson"

// Lite cannot run a presentation tool; provide no catalog or renderer.
func presentationRun(kind string, in *jsjson.Object) (any, bool)         { return nil, false }
func presentationValidateRun(root string, in *jsjson.Object) (any, bool) { return nil, false }
