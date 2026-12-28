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

// fix is one thing that would get a holder further with the token. Command is
// empty if there is nothing to run.
type fix struct {
	Text, Command string
}

// fixes says what is still missing before the token accepts the holder, and
// gives the command for what somebody can run. Holderpass runs none of them:
// the ones that change the token need its admin's key, which it never holds.
func (s *server) fixes(v desk.View) []fix {
	t := v.Token
	if t == nil || t.Problem != "" || v.Status == desk.Cancelled {
		return nil
	}
	switch t.Verdict {
	case chain.NotRegistered:
		return []fix{{
			Text: "Whoever runs the token registers the wallet. They put their own key and address in place of ADMIN_KEY and ADMIN_ADDRESS, and the holder's country in place of COUNTRY_CODE (the ISO 3166-1 number; Nigeria is 566).",
			Command: s.invoke(s.cfg.Registry, "add_identity",
				"--account "+v.Wallet,
				"--identity "+v.Identity,
				`--initial_profiles '[{"map":[{"key":{"symbol":"country"},"val":{"vec":[{"symbol":"Individual"},{"vec":[{"symbol":"Residence"},{"u32":COUNTRY_CODE}]}]}},{"key":{"symbol":"metadata"},"val":"void"}]}]'`,
				"--operator ADMIN_ADDRESS"),
		}}
	case chain.MissingClaim:
		var list []fix
		var untrusted []uint32
		for _, m := range t.Missing {
			topic := strconv.FormatUint(uint64(m.Topic), 10)
			switch {
			case !m.Trusted && m.Topic == v.Topic:
				untrusted = append(untrusted, m.Topic)
			case !m.Trusted:
				list = append(list, fix{Text: "Topic " + topic + ": the claim must come from an issuer the token trusts for it. Yours is not one."})
			case m.Topic == v.Topic:
				list = append(list, fix{Text: "Topic " + topic + ": they need to add a claim signed here. Send them the link below, or sign one first."})
			default:
				list = append(list, fix{Text: "Topic " + topic + ": the token accepts your claims for it. Approve them again with claim topic " + topic + "."})
			}
		}
		for _, topic := range untrusted {
			list = append(list, s.trust(t, topic))
		}
		return list
	}
	return nil
}

// trust is the command that makes the token accept our claims for topic. A
// token that already trusts us for other topics is given the whole list, as it
// replaces the one it has.
func (s *server) trust(t *desk.TokenView, topic uint32) fix {
	function := "add_trusted_issuer"
	if len(t.Ours) > 0 {
		function = "update_issuer_claim_topics"
	}
	var topics []string
	for _, n := range append(append([]uint32(nil), t.Ours...), topic) {
		topics = append(topics, strconv.FormatUint(uint64(n), 10))
	}
	return fix{
		Text: "The token does not accept claims from your issuer contract for topic " + strconv.FormatUint(uint64(topic), 10) + ". If it should, whoever runs the token adds it, with their own key and address in place of ADMIN_KEY and ADMIN_ADDRESS.",
		Command: s.invoke(t.Topics, function,
			"--trusted_issuer "+s.cfg.Issuer,
			"--claim_topics '["+strings.Join(topics, ",")+"]'",
			"--operator ADMIN_ADDRESS"),
	}
}

// invoke is a stellar-cli command for somebody else to run.
func (s *server) invoke(contract, function string, args ...string) string {
	lines := append([]string{
		"stellar contract invoke",
		"--network " + s.cfg.Network,
		"--source ADMIN_KEY",
		"--id " + contract,
		"-- " + function,
	}, args...)
	return strings.Join(lines, " \\\n  ")
}
