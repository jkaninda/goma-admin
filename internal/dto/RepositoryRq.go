package dto

type CreateRepositoryRq struct {
	Body struct {
		Name      string `json:"name" required:"true" minLength:"2" description:"Repository name" example:"gateway-configs"`
		URL       string `json:"url" required:"true" description:"Git clone URL" example:"https://github.com/org/configs.git"`
		Branch    string `json:"branch,omitempty" description:"Branch to track" example:"main"`
		AuthType  string `json:"authType,omitempty" enum:"token,basic,ssh" description:"Authentication type"`
		AuthValue string `json:"authValue,omitempty" description:"Auth credentials (PAT, user:pass, or SSH private key)"`
		// KnownHosts is required for ssh: host keys are always verified.
		KnownHosts    string `json:"knownHosts,omitempty" description:"known_hosts lines for SSH (ssh-keyscan <host>)"`
		WebhookSecret string `json:"webhookSecret,omitempty" description:"Secret that push webhooks must prove; webhooks are refused without one"`
	} `json:"body"`
}

type UpdateRepositoryRq struct {
	ID   int `param:"id" required:"true" description:"Repository ID"`
	Body struct {
		Name               string `json:"name" required:"true" minLength:"2" description:"Repository name"`
		URL                string `json:"url" required:"true" description:"Git clone URL"`
		Branch             string `json:"branch,omitempty" description:"Branch to track"`
		AuthType           string `json:"authType,omitempty" enum:"token,basic,ssh" description:"Authentication type"`
		AuthValue          string `json:"authValue,omitempty" description:"Auth credentials (leave empty to keep existing)"`
		KnownHosts         string `json:"knownHosts,omitempty" description:"known_hosts lines for SSH (ssh-keyscan <host>)"`
		WebhookSecret      string `json:"webhookSecret,omitempty" description:"Webhook secret (leave empty to keep existing)"`
		ClearWebhookSecret bool   `json:"clearWebhookSecret,omitempty" description:"Remove the webhook secret, disabling webhooks"`
		ClearAuth          bool   `json:"clearAuth,omitempty" description:"Remove the stored credentials"`
	} `json:"body"`
}

type RepositoryByIDRq struct {
	ID int `param:"id" required:"true" description:"Repository ID"`
}

type BrowseEntry struct {
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
	Path  string `json:"path"`
}

type SyncResult struct {
	Status string `json:"status"`
	Commit string `json:"commit,omitempty"`
}
