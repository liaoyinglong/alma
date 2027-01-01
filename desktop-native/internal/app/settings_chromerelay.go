package app

import (
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The browser extension: whether it is connected and in which browser, the
// chat's guide to adding it while it isn't (browser_guide.go), and under
// Advanced what hardly anyone needs: the token (the extension reads it from
// its folder), the folder, and a Chromium started with the extension in it.

func init() {
	settingsPages["chromeRelay"] = (*App).settingsChromeRelay
}

type chromeRelayState struct {
	tokenLoaded bool
	tokenBusy   bool
	token       string

	copied                  int // generation of the 2s "Copied" flash; 0 = off
	copyGen                 int
	regenerating, launching bool
	launchError             string

	// Multi-profile editing and grants state
	editingID    string
	editName     string
	profileErr   string
	profileBusy  string
	grants       []api.ChromeRelayTabGrant
	grantsLoaded time.Time
	grantsBusy   bool
}

// chromeRelayFlash sets *flag for 2s (setCopied(true) … setTimeout).
func (a *App) chromeRelayFlash(st *chromeRelayState, flag *int) {
	st.copyGen++
	gen := st.copyGen
	*flag = gen
	time.AfterFunc(2*time.Second, func() {
		a.update(func() {
			if *flag == gen {
				*flag = 0
			}
		})
	})
}

func (a *App) settingsChromeRelay(c *ui.Context, p *theme.Palette) {
	T := i18n.T
	a.bgdSync()
	status := a.bgd.status
	state := bgdNow(bgdInstall, status, a.bgd.again)
	sgStack(c, func() {
		sGroup(c.Key("cr-status"), p, "", func() {
			lead := ""
			if state == bgdReady { // until then the guide says it
				lead = T("browserGuide.lead", "Alma works in a tab group of its own and leaves your tabs alone.")
			}
			if status == nil {
				sLoadingRow(c, p)
				return
			}
			dot, label := p.MutedForeground.Alpha(.5), T("settings.chromeRelay.disconnected", "Not connected")
			if status.Connected {
				dot, label = g5Green500, T("settings.chromeRelay.connected", "Connected")
				if status.Browser != "" {
					label = T("browserGuide.connected", "Connected to {{browser}}", "browser", bgdName(status.Browser))
				}
			}
			if status.Outdated {
				dot, label = g5Yellow500, T("browserGuide.outdatedTitle", "Reload the extension once")
			}
			sRowOf(c, p, sRowSpec{title: label, desc: lead, lead: func() { g5Dot(c, dot) }})
		})
		if status != nil && state != bgdReady {
			sgMark(sgProbeSection, ui.Column(c.Key("cr-guide"))).Children(func() { a.bgdCard(c, p, nil, "", state, false) })
		}
		if status != nil && len(status.Profiles) > 0 {
			a.chromeRelayProfilesSection(c, p, status.Profiles)
		}
		a.chromeRelayGrantsSection(c, p)
		sAdvanced(c, p, "chromeRelay", nil, func() { a.chromeRelayAdvanced(c, p) })
	})
}

func chromeRelayProfileStateLabel(prof api.ChromeRelayProfile) string {
	switch prof.State {
	case "in_use":
		return i18n.T("settings.chromeRelay.stateInUse", "In use")
	case "standby":
		return i18n.T("settings.chromeRelay.stateStandby", "Standby")
	case "online":
		return i18n.T("settings.chromeRelay.stateOnline", "Online")
	default:
		return i18n.T("settings.chromeRelay.stateOffline", "Offline")
	}
}

func (a *App) chromeRelayProfilesSection(c *ui.Context, p *theme.Palette, profiles []api.ChromeRelayProfile) {
	st := pageState[chromeRelayState](&a.sw, "chromeRelay")
	T, client := i18n.T, a.client
	sGroup(c.Key("cr-profiles"), p, T("settings.chromeRelay.profilesTitle", "Chrome Profiles"), func() {
		for _, prof := range profiles {
			prof := prof
			dot := p.MutedForeground.Alpha(.4)
			if prof.Connected {
				dot = g5Green500
				if prof.State == "standby" {
					dot = g5Yellow500
				}
			}
			desc := chromeRelayProfileStateLabel(prof)
			if prof.Browser != "" {
				desc = bgdName(prof.Browser) + " · " + desc
			}
			if prof.IsDefault {
				desc += " · " + T("settings.chromeRelay.defaultBadge", "Default")
			}
			if !prof.Allowed {
				desc += " · " + T("settings.chromeRelay.agentBlocked", "Blocked")
			}
			alert := ""
			if st.editingID == prof.ID && st.profileErr != "" {
				alert = st.profileErr
			}
			sRowOf(c.Key("cr-prof-"+prof.ID), p, sRowSpec{
				title: prof.Name,
				desc:  desc,
				alert: alert,
				lead:  func() { g5Dot(c, dot) },
				control: func() {
					ui.Row(c.Key("actions")).Gap(6).AlignItems(ui.Center).Children(func() {
						if st.editingID == prof.ID {
							ui.TextInput(c.Key("rename-in"), &st.editName).Width(120)
							if sButton(c.Key("rename-save"), p, btnOutlineSm, T("settings.chromeRelay.save", "Save"), st.profileBusy == prof.ID).Clicked() && client != nil {
								st.profileBusy, st.profileErr = prof.ID, ""
								name := strings.TrimSpace(st.editName)
								go func() {
									_, err := client.ChromeRelayRenameProfile(a.ctx, prof.ID, name)
									a.update(func() {
										st.profileBusy = ""
										if err != nil {
											st.profileErr = err.Error()
											return
										}
										st.editingID = ""
									})
								}()
							}
							if sButton(c.Key("rename-cancel"), p, btnGhost, T("settings.chromeRelay.cancel", "Cancel"), false).Clicked() {
								st.editingID, st.profileErr = "", ""
							}
							return
						}
						if sSwitch(c.Key("allow"), p, T("settings.chromeRelay.allow", "Allow"), prof.Allowed) && client != nil {
							next := !prof.Allowed
							go func() {
								_, _ = client.ChromeRelayAllowProfile(a.ctx, prof.ID, next)
							}()
						}
						if sButton(c.Key("rename"), p, btnGhost, T("settings.chromeRelay.rename", "Rename"), false).Clicked() {
							st.editingID, st.editName, st.profileErr = prof.ID, prof.Name, ""
						}
						if !prof.IsDefault && sButton(c.Key("default"), p, btnOutlineSm, T("settings.chromeRelay.setDefault", "Set default"), st.profileBusy == prof.ID).Clicked() && client != nil {
							st.profileBusy = prof.ID
							go func() {
								_, _ = client.ChromeRelayDefaultProfile(a.ctx, prof.ID)
								a.update(func() { st.profileBusy = "" })
							}()
						}
						if prof.Connected && sButton(c.Key("disconnect"), p, btnGhost, T("settings.chromeRelay.disconnect", "Disconnect"), st.profileBusy == prof.ID).Clicked() && client != nil {
							st.profileBusy = prof.ID
							go func() {
								_ = client.ChromeRelayDisconnectProfile(a.ctx, prof.ID)
								a.update(func() { st.profileBusy = "" })
							}()
						}
					})
				},
			})
		}
	})
}

func (a *App) chromeRelayGrantsSection(c *ui.Context, p *theme.Palette) {
	st := pageState[chromeRelayState](&a.sw, "chromeRelay")
	T, client := i18n.T, a.client
	if client != nil && !st.grantsLoaded.IsZero() == false || (client != nil && time.Since(st.grantsLoaded) > 3*time.Second && !st.grantsBusy) {
		st.grantsBusy = true
		go func() {
			grants, err := client.ChromeRelayGrants(a.ctx, "")
			a.update(func() {
				st.grantsBusy = false
				st.grantsLoaded = time.Now()
				if err == nil {
					st.grants = grants
				}
			})
		}()
	}
	var active []api.ChromeRelayTabGrant
	for _, g := range st.grants {
		if g.Status == "pending" || g.Status == "approved" {
			active = append(active, g)
		}
	}
	if len(active) == 0 {
		return
	}
	sGroup(c.Key("cr-grants"), p, T("settings.chromeRelay.grantsTitle", "Authorized Original Tabs"), func() {
		for _, g := range active {
			g := g
			title := g.Title
			if title == "" {
				title = g.URL
			}
			desc := g.ProfileName + " · " + strings.Join(g.Scope, ", ")
			if g.URL != "" {
				desc += " · " + g.URL
			}
			sRowOf(c.Key("cr-grant-"+g.ID), p, sRowSpec{
				title: title,
				desc:  desc,
				lead: func() {
					dot := g5Green500
					if g.Status == "pending" {
						dot = g5Yellow500
					}
					g5Dot(c, dot)
				},
				control: func() {
					ui.Row(c.Key("grant-actions")).Gap(6).Children(func() {
						if g.Status == "pending" && sButton(c.Key("approve"), p, btnOutlineSm, T("settings.chromeRelay.approve", "Allow"), false).Clicked() && client != nil {
							go func() {
								_, _ = client.ChromeRelayApproveGrant(a.ctx, g.ID)
								a.update(func() { st.grantsLoaded = time.Time{} })
							}()
						}
						if sButton(c.Key("revoke"), p, btnGhost, T("settings.chromeRelay.revoke", "Stop"), false).Clicked() && client != nil {
							go func() {
								_, _ = client.ChromeRelayRevokeGrant(a.ctx, g.ID, "Stopped from Desktop settings")
								a.update(func() { st.grantsLoaded = time.Time{} })
							}()
						}
					})
				},
			})
		}
	})
}

func (a *App) chromeRelayAdvanced(c *ui.Context, p *theme.Palette) {
	st := pageState[chromeRelayState](&a.sw, "chromeRelay")
	T, client := i18n.T, a.client
	if !st.tokenLoaded && !st.tokenBusy && client != nil {
		st.tokenBusy = true
		go func() {
			tok, err := client.ChromeRelayToken(a.ctx)
			a.update(func() {
				st.tokenBusy = false
				st.tokenLoaded = true
				if err == nil {
					st.token = tok
				}
			})
		}()
	}
	if s := a.bgd.status; s != nil && s.ExtensionPath != "" {
		sRow(c.Key("cr-folder"), p, T("settings.chromeRelay.extensionPath", "Extension folder"), s.ExtensionPath, func() {
			if a.ux59Local() && sButton(c.Key("cr-reveal"), p, btnOutlineSm, fileRevealLabel(), false).Clicked() {
				fileReveal(s.ExtensionPath)
			}
		})
	}
	sRow(c.Key("cr-token"), p, T("settings.chromeRelay.authToken", "Auth token"), T("settings.chromeRelay.tokenDescription", "The extension reads it from its folder. Keep it secret."), func() {
		if sButton(c.Key("cr-regen"), p, btnGhost, T("settings.chromeRelay.regenerate", "Regenerate"), st.regenerating).Clicked() && !st.regenerating && client != nil {
			a.g5Confirm(T("settings.chromeRelay.regenerateConfirm", ""), func() {
				st.regenerating = true
				go func() {
					tok, err := client.ChromeRelayRegenerateToken(a.ctx)
					a.update(func() {
						st.regenerating = false
						if err == nil && tok != "" {
							st.token = tok
						}
					})
				}()
			})
		}
		icon, label := siChromeRelayCopy, T("settings.chromeRelay.copy", "Copy")
		if st.copied != 0 {
			icon, label = siChromeRelayCheck, T("settings.chromeRelay.copied", "Copied")
		}
		if sButtonIcon(c.Key("cr-copy-token"), p, btnOutlineSm, icon, false, label, st.token == "").Clicked() && st.token != "" {
			c.WriteClipboard(st.token)
			a.chromeRelayFlash(st, &st.copied)
		}
	})
	sRowOf(c.Key("cr-launch"), p, sRowSpec{title: T("settings.chromeRelay.launchWithExtension", "Start Chromium with the extension"),
		desc: T("settings.chromeRelay.launchDescription", ""), alert: st.launchError, control: func() {
			if sButton(c.Key("cr-launch-btn"), p, btnOutlineSm, T("settings.chromeRelay.launchChrome", "Start"), st.launching || client == nil).Clicked() && !st.launching && client != nil {
				st.launching, st.launchError = true, ""
				go func() {
					err := client.ChromeRelayLaunchChrome(a.ctx)
					a.update(func() {
						st.launching = false
						if err != nil {
							st.launchError = chromeRelayLaunchText(err)
						}
					})
				}()
			}
		}})
}

func chromeRelayLaunchText(err error) string {
	var le *api.ChromeRelayLaunchError
	if errors.As(err, &le) {
		switch le.Code {
		case "LOAD_EXTENSION_UNSUPPORTED":
			return i18n.T("settings.chromeRelay.launchUnsupported", "")
		case "CHROME_NOT_FOUND":
			return i18n.T("settings.chromeRelay.launchNotFound", "")
		}
	}
	return i18n.T("settings.chromeRelay.launchFailed", "")
}
