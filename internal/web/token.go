package web

import (
	"strconv"
	"strings"

	"github.com/holderpass/holderpass/internal/chain"
	"github.com/holderpass/holderpass/internal/desk"
)

// tokenAnswer is what the screen says about a holder's wallet and the token.
type tokenAnswer struct {
	Label string // short, for the list
	Kind  string // badge colour: ok, bad or off
	Note  string // a sentence or two, for the holder's page
}

func describeToken(v desk.View) tokenAnswer {
	t := v.Token
	switch {
	case t == nil:
		return tokenAnswer{}
	case t.Problem != "":
		return tokenAnswer{"Token: could not check", "bad", t.Problem}
	case t.Verdict == chain.NoVerdict:
		return tokenAnswer{"Token: not checked (no wallet)", "off", "No wallet address is recorded for this holder, so the token was not asked. Add it below."}
	case v.Status == desk.Cancelled && t.Verdict == chain.Passes:
		return tokenAnswer{"Token: still accepts them", "bad", "You cancelled this holder, but the token still accepts their wallet. It does not require your claim from them, or another issuer's claim covers it."}
	}
	switch t.Verdict {
	case chain.Passes:
		return tokenAnswer{"Token: checks pass", "ok", "The wallet is registered to this identity, is not frozen, and has the claims the token requires. The token's own limit rules, such as a maximum per holder, are not checked."}
	case chain.Paused:
		return tokenAnswer{"Token: will refuse (paused)", "bad", "The token is paused: it refuses every transfer."}
	case chain.Frozen:
		return tokenAnswer{"Token: will refuse (wallet frozen)", "bad", "The token has frozen this wallet."}
	case chain.NotRegistered:
		return tokenAnswer{"Token: will refuse (wallet not registered)", "bad", "The token's registry does not know this wallet."}
	case chain.OtherIdentity:
		return tokenAnswer{"Token: reads another identity", "bad", "The token reads this wallet's claims from " + t.Identity + ", not from the identity listed here. Check both addresses."}
	case chain.MissingClaim:
		var topics []string
		for _, m := range t.Missing {
			topics = append(topics, strconv.FormatUint(uint64(m.Topic), 10))
		}
		missing := "no valid claim for topic " + strings.Join(topics, " and ")
		return tokenAnswer{"Token: will refuse (" + missing + ")", "bad", "The token requires a claim for each of its topics, and this identity has " + missing + "."}
	default:
		return tokenAnswer{"Token: will refuse", "bad", "The token's verifier refuses this wallet, and the reason could not be found."}
	}
}
