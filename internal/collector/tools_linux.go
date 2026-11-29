package collector

// systemTool returns the first of the absolute paths that exists and passes trustedTool, or "" when none does.
func systemTool(candidates ...string) string {
	for _, candidate := range candidates {
		if path, ok := resolveTool(candidate); ok && trustedTool(path) == nil {
			return path
		}
	}
	return ""
}
