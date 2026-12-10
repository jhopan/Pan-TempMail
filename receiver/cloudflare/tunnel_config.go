package cloudflare

import (
	"encoding/json"
	"net/http"
	"net/url"
)

// IngressRule is the view of one tunnel ingress rule: the hostname it serves and the local
// service behind it. A rule without a Hostname is the catch-all and must stay last.
type IngressRule struct {
	Hostname string `json:"hostname,omitempty"`
	Service  string `json:"service"`
}

type tunnelConfiguration struct {
	Config struct {
		// rawRules disimpan apa adanya: konfigurasi tunnel bisa memuat field per-aturan
		// (originRequest, path, dan seterusnya) yang tidak kita kelola. Menulis ulang
		// konfigurasi tanpa field itu akan menghapusnya dari tunnel operator.
		Ingress []json.RawMessage `json:"ingress"`
	} `json:"config"`
}

func tunnelConfigurationPath(accountID, tunnelID string) string {
	return "/accounts/" + url.PathEscape(accountID) + "/cfd_tunnel/" + url.PathEscape(tunnelID) + "/configurations"
}

// ingressView membaca hostname/service dari aturan mentah, mengabaikan field lain.
func ingressView(raw json.RawMessage) IngressRule {
	var rule struct {
		Hostname string `json:"hostname"`
		Service  string `json:"service"`
	}
	if err := json.Unmarshal(raw, &rule); err != nil {
		return IngressRule{}
	}
	return IngressRule{Hostname: rule.Hostname, Service: rule.Service}
}

// rawIngress membaca daftar aturan sebagai JSON mentah agar field yang tidak kita kelola utuh.
func (c *Client) rawIngress(accountID, tunnelID string) ([]json.RawMessage, error) {
	raw, err := c.doJSON(http.MethodGet, tunnelConfigurationPath(accountID, tunnelID), nil)
	if err != nil {
		return nil, err
	}
	var payload tunnelConfiguration
	if err := decode(raw, "tunnel configuration", &payload); err != nil {
		return nil, err
	}
	return payload.Config.Ingress, nil
}

// TunnelIngress reads the ingress rules of a remotely managed tunnel.
func (c *Client) TunnelIngress(accountID, tunnelID string) ([]IngressRule, error) {
	raws, err := c.rawIngress(accountID, tunnelID)
	if err != nil {
		return nil, err
	}
	rules := make([]IngressRule, 0, len(raws))
	for _, raw := range raws {
		rules = append(rules, ingressView(raw))
	}
	return rules, nil
}

// SetTunnelIngress puts the rule for hostname in place and returns the full new list.
//
// Aturan untuk hostname lain, termasuk field yang tidak kita kelola (originRequest dan
// sejenisnya), disalin apa adanya; aturan untuk hostname yang sama diganti di tempatnya
// sehingga posisinya tidak berubah; catch-all dijamin ada di akhir.
func (c *Client) SetTunnelIngress(accountID, tunnelID, hostname, service string) ([]IngressRule, error) {
	current, err := c.rawIngress(accountID, tunnelID)
	if err != nil {
		return nil, err
	}

	rules := make([]json.RawMessage, 0, len(current)+1)
	var catchAll json.RawMessage
	placed := false
	for _, raw := range current {
		view := ingressView(raw)
		if view.Hostname == "" {
			if catchAll == nil {
				catchAll = raw
			}
			continue
		}
		if view.Hostname == hostname {
			if !placed {
				rules = append(rules, mustRuleJSON(IngressRule{Hostname: hostname, Service: service}))
				placed = true
			}
			continue
		}
		rules = append(rules, raw)
	}
	if !placed {
		rules = append(rules, mustRuleJSON(IngressRule{Hostname: hostname, Service: service}))
	}
	if catchAll == nil {
		catchAll = mustRuleJSON(IngressRule{Service: "http_status:404"})
	}
	rules = append(rules, catchAll)

	var payload tunnelConfiguration
	payload.Config.Ingress = rules
	if _, err := c.doJSON(http.MethodPut, tunnelConfigurationPath(accountID, tunnelID), payload); err != nil {
		return nil, err
	}

	views := make([]IngressRule, 0, len(rules))
	for _, raw := range rules {
		views = append(views, ingressView(raw))
	}
	return views, nil
}

// mustRuleJSON membentuk satu aturan minimal; hanya dipakai untuk aturan yang kita buat sendiri.
func mustRuleJSON(rule IngressRule) json.RawMessage {
	encoded, err := json.Marshal(rule)
	if err != nil {
		// IngressRule hanya berisi string, jadi Marshal tidak bisa gagal; kembalian kosong
		// lebih baik daripada panik di jalur permintaan.
		return json.RawMessage(`{}`)
	}
	return encoded
}
