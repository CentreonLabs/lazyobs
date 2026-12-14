package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CentreonLabs/lazyobs/internal/api"
	tui "github.com/CentreonLabs/lazyobs/internal/app"
	"github.com/CentreonLabs/lazyobs/internal/config"
	"github.com/CentreonLabs/lazyobs/internal/keychain"
	"github.com/CentreonLabs/lazyobs/internal/ui/connect"
	"github.com/CentreonLabs/lazyobs/internal/ui/orgs"
	"github.com/CentreonLabs/lazyobs/internal/ui/settings"
	"github.com/CentreonLabs/lazyobs/internal/ui/splash"
	"github.com/CentreonLabs/lazyobs/internal/ui/theme"
)

// checkOrg runs an empty search: it fails on a wrong organization code or
// token (the platform answers 401 to both).
func checkOrg(ctx context.Context, url, org string, r connect.Request) error {
	client, err := api.New(url, org, r.Token)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	start := int64(-60)
	if _, err := client.SearchLogs(ctx, api.LogSearchRequest{Query: "*", Start: &start, MaxHits: 0}); err != nil {
		return fmt.Errorf("cannot reach organization %q: %w", org, err)
	}
	return nil
}

// connectOrg checks an organization, keeps its token in the keychain and
// saves it as the current context of the configuration.
func (a *app) connectOrg(ctx context.Context, r connect.Request) (string, error) {
	url := r.URL
	if url == "" {
		url = config.DefaultURL
	}
	if err := checkOrg(ctx, url, r.Org, r); err != nil {
		return "", err
	}
	path := a.configPath()
	kc := a.keychain(filepath.Join(filepath.Dir(path), "tokens"))
	saved, err := kc.Save(ctx, r.Name, r.Token)
	if err != nil {
		return "", fmt.Errorf("could not keep the token: %w", err)
	}
	u := config.ContextUpdate{Org: &r.Org}
	if r.URL != "" {
		u.URL = &r.URL
	}
	switch {
	case saved.TokenCommand != "":
		u.TokenCommand = &saved.TokenCommand
	case saved.TokenKeychain != "":
		u.TokenKeychain = &saved.TokenKeychain
	default:
		u.TokenFile = &saved.TokenFile
	}
	if err := config.SetContext(path, r.Name, u); err != nil {
		return "", err
	}
	if err := config.UseContext(path, r.Name); err != nil {
		return "", err
	}
	return saved.Where, nil
}

// needsOnboarding tells whether lazyobs should ask for an organization:
// nothing tells it which one to open (no context in the configuration, no
// environment variable) and a person is at the terminal to answer. Scripts
// get the error explaining how to configure it instead.
func (a *app) needsOnboarding() bool {
	if !a.interactive() || a.overrides.Org != "" || a.overrides.Context != "" ||
		a.env.Getenv(config.EnvOrg) != "" || a.env.Getenv(config.EnvToken) != "" || a.env.Getenv(config.EnvContext) != "" {
		return false
	}
	f, _, err := config.ReadFile(a.configPath())
	return err == nil && len(f.Contexts) == 0
}

// onboarding is the result of the first start screen.
type onboarding int

const (
	onboardQuit onboarding = iota
	onboardConnected
	onboardDemo
)

// onboard runs the connection form alone, full screen.
func (a *app) onboard(ctx context.Context) (onboarding, error) {
	th := theme.New(true)
	m := &onboardModel{theme: th}
	m.form = connect.New(connect.Options{
		TokenStore: a.tokenStore(a.configPath()),
		Theme:      th, DefaultURL: config.DefaultURL, OfferDemo: true, Connect: a.connectOrg,
	})
	if _, err := tea.NewProgram(m, tea.WithContext(ctx)).Run(); err != nil &&
		!errors.Is(err, tea.ErrProgramKilled) && !errors.Is(err, tea.ErrInterrupted) {
		return onboardQuit, err
	}
	if m.done != nil {
		fmt.Fprintf(a.out, "Connected to %s; the token is in the %s.\n", m.done.Org, m.done.Where)
	}
	return m.outcome, nil
}

type onboardModel struct {
	theme         *theme.Theme
	form          *connect.Model
	width, height int
	outcome       onboarding
	done          *connect.DoneMsg
}

func (m *onboardModel) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.form.Init())
}

func (m *onboardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.BackgroundColorMsg:
		*m.theme = *theme.New(msg.IsDark())
		return m, nil
	case connect.DoneMsg:
		m.outcome, m.done = onboardConnected, &msg
		return m, tea.Quit
	case connect.DemoMsg:
		m.outcome = onboardDemo
		return m, tea.Quit
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	return m, m.form.Update(msg)
}

func (m *onboardModel) View() tea.View {
	v := tea.NewView(m.form.View(m.width, m.height))
	v.AltScreen = true
	v.WindowTitle = "lazyobs — connect to an organization"
	return v
}

// orgPicker returns the organization picker of a session on current (a
// context name, empty for the environment) or on the demo.
func (a *app) orgPicker(th *theme.Theme, current string, demo bool) func() tui.Modal {
	return func() tui.Modal {
		path := a.configPath()
		f, _, err := config.ReadFile(path)
		if err != nil {
			f = &config.File{}
		}
		var entries []orgs.Entry
		for _, name := range f.Names() {
			c := f.Contexts[name]
			url := c.URL
			if url == config.DefaultURL {
				url = ""
			}
			entries = append(entries, orgs.Entry{Name: name, Org: c.Org, URL: url, Infra: c.Kind == config.KindInfra})
		}
		return orgs.New(orgs.Options{
			Theme: th, Entries: entries, Current: current, Demo: demo,
			NewForm: func() *connect.Model {
				return connect.New(connect.Options{
					TokenStore: a.tokenStore(a.configPath()),
					Theme:      th, DefaultURL: config.DefaultURL, Cancellable: true, Connect: a.connectOrg,
					Exists: func(name string) bool { _, ok := f.Contexts[name]; return ok },
				})
			},
			Switch: func(name string) tea.Cmd {
				if err := config.UseContext(path, name); err != nil {
					return tui.Notify(tui.LevelError, "could not switch: %v", err)
				}
				return tui.Exit(switchTo{context: name})
			},
			Added: func(name, org, where string) tea.Cmd {
				return tui.Exit(switchTo{context: name, notice: fmt.Sprintf("connected to %s; its API token is in the %s", org, where)})
			},
			OpenDemo: func() tea.Cmd { return tui.Exit(switchTo{demo: true}) },
		})
	}
}

// tokenWhere tells the user where the token of a context is.
func tokenWhere(c config.Context) string {
	switch {
	case strings.HasPrefix(c.TokenCommand, "security find-generic-password"):
		return "macOS Keychain"
	case strings.HasPrefix(c.TokenCommand, "secret-tool lookup"):
		return "Secret Service"
	case c.TokenKeychain != "":
		return "Windows Credential Manager"
	case c.TokenCommand != "":
		return "output of: " + c.TokenCommand
	case c.TokenFile != "":
		return "file " + c.TokenFile
	case !c.Token.IsZero():
		return "configuration file"
	}
	return "environment"
}

// settingsWindow returns the settings of a session on current (a context
// name, empty for the environment or the demo).
func (a *app) settingsWindow(ctx context.Context, th *theme.Theme, current string) func() tui.Modal {
	return func() tui.Modal {
		path := a.configPath()
		f, _, err := config.ReadFile(path)
		if err != nil {
			f = &config.File{}
		}
		splashes := []string{splashRotate}
		for _, anim := range splash.Animations {
			splashes = append(splashes, anim.Name)
		}
		opts := settings.Options{
			Theme: th, DefaultURL: config.DefaultURL,
			Choices: []settings.Choice{
				{Key: "splash", Label: "Startup animation", Values: append(splashes, splashOff), Value: f.Splash, Help: "each in turn, one, or none"},
				{Key: "logo-font", Label: "Logo in the header", Values: []string{"auto", "on", "off"}, Value: f.LogoFont, Help: "auto: when its font is installed"},
			},
			SetChoice: func(key, value string) error { return config.SetSetting(path, key, value) },
		}
		c, ok := f.Contexts[current]
		if !ok {
			return settings.New(opts)
		}
		reopen := func(notice string) tea.Cmd { return tui.Exit(switchTo{context: current, notice: notice}) }
		opts.Org = &settings.Org{Name: current, Org: c.Org, URL: c.URL, TokenWhere: tokenWhere(c)}
		opts.SetURL = func(url string) tea.Cmd {
			if err := config.SetContext(path, current, config.ContextUpdate{URL: &url}); err != nil {
				return tui.Notify(tui.LevelError, "could not save the URL: %v", err)
			}
			return reopen("API URL of " + current + " saved: " + orDefault(url, config.DefaultURL))
		}
		opts.TokenForm = func() *connect.Model {
			return connect.New(connect.Options{
				TokenStore: a.tokenStore(path),
				Theme:      th, DefaultURL: config.DefaultURL, Cancellable: true, Connect: a.connectOrg,
				Prefill: &connect.Request{Name: current, Org: c.Org, URL: c.URL},
				Exists: func(name string) bool {
					_, taken := f.Contexts[name]
					return taken && name != current
				},
			})
		}
		opts.Reopen = func(where string) tea.Cmd {
			return reopen("API token of " + current + " checked and saved in the " + where)
		}
		opts.Remove = func() tea.Cmd {
			kc := a.keychain(filepath.Join(filepath.Dir(path), "tokens"))
			saved := keychain.Saved{TokenCommand: c.TokenCommand, TokenKeychain: c.TokenKeychain, TokenFile: config.ExpandHome(c.TokenFile)}
			if err := kc.Forget(ctx, current, saved); err != nil {
				return tui.Notify(tui.LevelError, "could not remove the token of %s: %v", current, err)
			}
			next, err := config.DeleteContext(path, current)
			if err != nil {
				return tui.Notify(tui.LevelError, "could not remove %s: %v", current, err)
			}
			if next == "" {
				return tui.Exit(switchTo{onboard: true})
			}
			return tui.Exit(switchTo{context: next})
		}
		return settings.New(opts)
	}
}

func orDefault(v, def string) string {
	if v == "" {
		return def + " (default)"
	}
	return v
}

// tokenStore says where a token entered in the interface goes.
func (a *app) tokenStore(configPath string) string {
	where, inKeychain := a.keychain(filepath.Join(filepath.Dir(configPath), "tokens")).Destination()
	if inKeychain {
		return "the " + where
	}
	return where + " (no system keychain found)"
}
