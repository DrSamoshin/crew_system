// Command server is the Crew System service: the API under /v1, the health probes under
// /health and the web under /.
//
// On start it applies the embedded migrations under an advisory lock, then serves. Given
// arguments, it runs a one-off command instead — see command.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/config"
	"github.com/DrSamoshin/crew_system/backend/internal/database"
	"github.com/DrSamoshin/crew_system/backend/internal/feature"
	"github.com/DrSamoshin/crew_system/backend/internal/server"
	"github.com/DrSamoshin/crew_system/backend/internal/webui"
	"github.com/DrSamoshin/crew_system/backend/migrations"
)

// version is the commit sha, set at build time: -ldflags "-X main.version=<sha>".
var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Without a command the binary only serves; commands so far all belong to sign_in.
	if flags, args := feature.Production(), os.Args[1:]; flags.SignIn && len(args) > 0 {
		return command(ctx, flags, args,
			func(ctx context.Context) (audit.Beginner, func(), error) {
				pool, err := database.Open(ctx, cfg.DatabaseURL)
				if err != nil {
					return nil, nil, err
				}
				return pool, pool.Close, nil
			})
	}

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		return err
	}

	api := server.New(database.NewHealth(pool), version)
	flags := feature.Production()
	if flags.SignIn {
		h, tokens, signInCfg, err := newSignIn(ctx, pool)
		if err != nil {
			return err
		}
		api.WithSignIn(h)
		// The organisation endpoints need a signed-in user, so they come with sign-in.
		if flags.Orgs {
			api.WithOrgs(&server.Orgs{Pool: pool, Tokens: tokens, PublicURL: signInCfg.PublicURL,
				RegistrationTTL: cfg.RegistrationInvitationTTL, InvitationTTL: cfg.InvitationTTL})
			// Appointing and removing administrators authenticates as the organisation endpoints do.
			if flags.PlatformAdmin {
				api.WithPlatformAdmin()
				if flags.AuditFilters {
					api.WithAuditFilters()
				}
			}
			if flags.Settings {
				api.WithSettings()
			}
			// The lists in the settings and the taxes in the payroll.
			if flags.PayTaxes {
				api.WithPayTaxes()
			}
			// Common costs by opening hours, in the payroll, the month report and the hour of a point; the profit of a
			// month; the tax and the card fee in the settings.
			if flags.MonthEconomics {
				api.WithMonthEconomics()
			}
			// VAT in the settings, and the rate of a cost, of equipment and of a supply.
			if flags.VAT {
				api.WithVAT()
			}
			if flags.Roles {
				api.WithRoles()
			}
			if flags.Claude {
				api.WithClaude()
				h.WithClaude()
			}
			if flags.Catalogue {
				api.WithCatalogue()
				if flags.PackContents {
					api.WithPackContents()
				}
				if flags.Consumables {
					api.WithConsumables()
				}
				if flags.CatalogueCardClear {
					api.WithCatalogueCardClear()
				}
				if flags.CategoryFields {
					api.WithCategoryFields()
				}
			}
			if flags.DiscountsAndTags {
				api.WithDiscountsAndTags()
			}
			if flags.Sales {
				api.WithSales()
			}
			if flags.Stock {
				api.WithStock()
				if flags.Conversion {
					api.WithConversion()
				}
				if flags.StockLimits {
					api.WithStockLimits()
					if flags.Restocking {
						api.WithRestocking()
					}
					if flags.LimitsTabAndCard {
						api.WithLimitsTabAndCard()
					}
				}
			}
			if flags.OrdersToStock {
				api.WithOrdersToStock()
			}
			if flags.Shipments {
				api.WithShipments()
			}
			if flags.Costs {
				api.WithCosts()
				if flags.CostPointsOffered {
					api.WithCostPointsOffered()
				}
				if flags.MonthReport {
					api.WithMonthReport()
					if flags.IngredientsReport {
						api.WithIngredientsReport()
					}
				}
			}
			if flags.Equipment {
				api.WithEquipment()
			}
			if flags.Staff {
				api.WithStaff()
				if flags.DeleteEmployee {
					api.WithDeleteEmployee()
				}
			}
			if flags.Absences {
				api.WithAbsences()
				if flags.AbsenceClearsShifts {
					api.WithAbsenceClearsShifts()
				}
			}
			if flags.Calendar {
				api.WithCalendar()
			}
			if flags.Points {
				api.WithPoints()
				if flags.PointCloseNamesEmployee {
					api.WithPointCloseNamesEmployee()
				}
			}
			if flags.Shifts {
				api.WithShifts()
				if flags.ScheduleDetails {
					api.WithScheduleDetails()
				}
				if flags.ScheduleAllPoints {
					api.WithScheduleAllPoints()
				}
				if flags.ScheduleOneRole {
					api.WithScheduleOneRole()
				}
			}
			if flags.PayOneWay {
				api.WithPayOneWay()
			}
			if flags.Landing {
				api.WithLanding()
			}
			if flags.MyVacationBalance {
				api.WithMyVacationBalance()
			}
			if flags.Currency {
				api.WithCurrency(cfg.Currency)
			}
			if flags.Me {
				api.WithMe()
				if flags.MeEmail {
					api.WithMeEmail()
				}
			}
			if flags.Payroll {
				api.WithPayroll()
				if flags.PayrollParts {
					api.WithPayrollParts()
				}
			}
		}
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.Handler(api, webui.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.HTTPAddr, "version", version)
		errs <- srv.ListenAndServe()
	}()

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
