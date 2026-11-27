package branding

const DefaultDomain = "site.example.invalid"

func Domain(domain string) string {
	if domain == "" {
		return DefaultDomain
	}
	return domain
}

func URL(domain string) string { return "https://" + Domain(domain) }
