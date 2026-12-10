package httpjson

import "context"

// fetchWithOAuth runs fetchOnce with an access token from the oauth2 block.
// A query answered with 401 with a token that has worked before (revoked or
// expired early) drops it and is retried once with a new token. A token
// rejected before any query was accepted with it is not replaced right away:
// the client's grant (audience, scope, roles), not the token, is the problem.
// A 403 is a per-query error; the token is kept.
func (c *Client) fetchWithOAuth(ctx context.Context, key string) (any, error) {
	tok, err := c.oauth.Token(ctx)
	if err != nil {
		return nil, err
	}
	doc, err := c.fetchOnce(ctx, key, tok)
	if !rejected(err) {
		if err == nil {
			c.oauth.Accept(tok)
		}
		return doc, err
	}
	if c.oauth.Reject(tok, err) {
		return nil, err
	}
	if tok, err = c.oauth.Token(ctx); err != nil {
		return nil, err
	}
	doc, err = c.fetchOnce(ctx, key, tok)
	switch {
	case rejected(err):
		c.oauth.Reject(tok, err)
	case err == nil:
		c.oauth.Accept(tok)
	}
	return doc, err
}
