package app

import "slices"

// A Lite client can attach to a Full server. Filter discovery, not stored pins or history.
func visibleCrystalRefs[T any](rows []T, kind func(T) string) []T {
	if liteSectionAvailable(featCrystal) {
		return rows
	}
	return slices.DeleteFunc(rows, func(row T) bool { k := kind(row); return k == "crystal" || k == "bundle" })
}
