package main

// Provider holds static, hand-maintained facts rclone does not report.
// shortcut: values are from provider docs as of 2026; review when a provider changes plans.
type Provider struct {
	Label  string   `json:"label"`
	Color  string   `json:"color"`
	Limits []string `json:"limits"`
}

var providers = map[string]Provider{
	"drive": {"Google Drive", "#4285F4", []string{
		"Gratis: 15 GB compartidos con Gmail y Fotos",
		"Subida máx. 750 GB por día por cuenta",
		"Archivo máx. 5 TB",
		"Usa tu propio client_id: el compartido de rclone tiene cuota limitada",
	}},
	"onedrive": {"OneDrive", "#0078D4", []string{
		"Gratis: 5 GB",
		"Archivo máx. 250 GB",
		"Rutas máx. 400 caracteres",
	}},
	"box": {"Box", "#0061D5", []string{
		"Gratis: 10 GB",
		"Archivo máx. 250 MB en plan gratis",
	}},
	"dropbox": {"Dropbox", "#0061FF", []string{
		"Gratis: 2 GB",
		"Plan gratis: máximo 3 dispositivos vinculados",
	}},
	"pcloud": {"pCloud", "#17BED0", []string{
		"Gratis: hasta 10 GB",
	}},
	"mega": {"MEGA", "#D9272E", []string{
		"Gratis: 20 GB",
		"Límite de transferencia variable en plan gratis",
	}},
}

func providerInfo(t string) Provider {
	if p, ok := providers[t]; ok {
		return p
	}
	return Provider{Label: t, Color: "#8B95A7"}
}
