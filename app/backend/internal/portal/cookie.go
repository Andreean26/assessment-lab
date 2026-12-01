package portal

import "net/http"

func CookieNames(secure bool) (portal, oauth string) {
	if secure {
		return "__Secure-cap_portal", "__Secure-cap_portal_oauth"
	}
	return "cap_portal", "cap_portal_oauth"
}

// SessionCookie is the 12-hour HttpOnly portal cookie.
func SessionCookie(secure bool, value string, maxAge int) *http.Cookie {
	name, _ := CookieNames(secure)
	return &http.Cookie{
		Name: name, Value: value, Path: CookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	}
}

func ClearSessionCookie(secure bool) *http.Cookie {
	return SessionCookie(secure, "", -1)
}

// OAuthCookie is the 10-minute login transaction cookie.
func OAuthCookie(secure bool, value string) *http.Cookie {
	_, name := CookieNames(secure)
	return &http.Cookie{
		Name: name, Value: value, Path: OAuthCallbackPath, MaxAge: 600,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	}
}

func ClearOAuthCookie(secure bool) *http.Cookie {
	c := OAuthCookie(secure, "")
	c.MaxAge = -1
	return c
}
