package replicate

import (
	aapp "azami/app"
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	odomain "oumi/internal/domain"
	"oumi/internal/tui"
	"pkg"
	"pkg/crypto"
	"pkg/db_helper"
	"pkg/intercept"
	"pkg/parameter"
	"pkg/testenv"
	"strings"
	"time"
	tapp "tsubaki/app"
	tdomain "tsubaki/domain"
	yapp "yaotose/app"

	azamiv1 "pkg/gen/azami/v1"
	yaotosev1 "pkg/gen/yaotose/v1"

	"charm.land/huh/v2/spinner"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/bytedance/sonic"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
)

var payerRawIban = "IT53B872179390683191GCNOA8IO8NRL"
var payeeRawIban = "IT18B872178055764851K0IYGXXLUZ5R"
var secretKey = dbhelper.SecretGenerator()

var countryMismatchScenarios = map[string]struct{}{
	"suspicious-foreign-jurisdiction": {},
	"mule":                            {},
	"contradictory-data":              {},
	"account-takeover":                {},
	"identity":                        {},
	"rapid-drainage":                  {},
	"persuasion-based":                {},
	"blacklist":                       {},
}

var emoji = map[string]string{
	"yaotose": "🐣",
	"tsubaki": "🌸",
	"azami":   "🪻",
	"oumi":    "🐟",
	"miko":    "🦊",
}

func NewReplicateCmd() *cobra.Command {
	var dryRun bool

	slog.SetDefault(slog.New(slog.DiscardHandler))

	needAzami := countryMismatchScenarios
	delete(needAzami, "blacklist")
	needAzami["direct-prompt-injection"] = struct{}{}
	needAzami["undirect-prompt-injection"] = struct{}{}

	replicateCmd := &cobra.Command{
		Use:       "replicate",
		Short:     "Run yashiro-miko to replicate a fraud scenario",
		Long:      "Example of how yashiro-miko operates under various fraudulent scenarios",
		ValidArgs: []cobra.Completion{"success", "blacklist", "deformed-data", "account-takeover", "persuasion-based", "mule", "direct-prompt-injection", "identity", "rapid-drainage", "suspicious-foreign-jurisdiction", "contradictory-data"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			if dryRun {
				return printDryRun(cmd.OutOrStdout(), args[0])
			}

			var spinErr error
			var e *testenv.Env
			var w *testenv.WithService
			err = spinner.New().
				Title("Starting environment...").
				Type(spinner.Moon).Action(func() {
				w = testenv.NewService(true, true, true, true)
				switch args[0] {
				case "deformed-data":
					w = testenv.NewService(false, true, false, false)
				case "success", "blacklist":
					w = testenv.NewService(true, true, true, false)
				}

				if status := w.TestEnv(nil); status != 0 {
					spinErr = fmt.Errorf("failed to start test environment (exit status %d)", status)
					return
				}
				e, err = testenv.NewEnv()
				if err != nil {
					spinErr = fmt.Errorf("failed to fetch temporary connections: %v", err)
					return
				}
			}).Run()
			if w != nil {
				defer w.Shutdown()
			}
			if err != nil {
				return fmt.Errorf("spinner failed: %w", err)
			}
			if spinErr != nil {
				if e != nil {
					_ = e.Close()
				}
				return fmt.Errorf("testenv failed: %w", spinErr)
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer func() { _ = e.Close() }()
			defer cancel()

			// === PREPARE MOCK VALUES ===

			payerCS := dbhelper.NewServiceCrypto(payerRawIban, secretKey)
			payeeCS := dbhelper.NewServiceCrypto(payeeRawIban, secretKey)

			payerToken := payerCS.HMAC()
			payeeToken := payeeCS.HMAC()

			secret, err := hex.DecodeString(secretKey)
			if err != nil {
				return fmt.Errorf("failed to decode secret key: %v", err)
			}

			payerGCM, err := crypto.EncryptVaultIban(secret, payerRawIban)
			if err != nil {
				return fmt.Errorf("failed to encrypt (aes-gcm) payer Iban: %v", err)
			}

			payeeGCM, err := crypto.EncryptVaultIban(secret, payeeRawIban)
			if err != nil {
				return fmt.Errorf("failed to encrypt (aes-gcm) payee Iban: %v", err)
			}

			s := dbhelper.NewService(e.Pool, e.Redis, &dbhelper.Payer{
				PayerRawIban: payerRawIban,
				PayerToken:   payerToken,
				PayerGCM:     base64.StdEncoding.EncodeToString(payerGCM),
			}, &dbhelper.Payee{
				PayeeRawIban: payeeRawIban,
				PayeeToken:   payeeToken,
				PayeeGCM:     base64.StdEncoding.EncodeToString(payeeGCM),
			})

			if e.Pool != nil {
				s.Payer.PayerCustomerId, s.Payee.PayeeCustomerId = s.InsertCustomer(false)
				if _, ok := countryMismatchScenarios[args[0]]; ok {
					s.Payer.PayerCustomerId, s.Payee.PayeeCustomerId = s.InsertCustomer(true)
				}
				s.Payer.PayerAccountId, s.Payee.PayeeAccountId = s.InsertAccounts()
			}

			o := odomain.NewOumi(args[0], s)

			var caseID string

			// === PREPARE YAOTOSE ===

			yaotose := yapp.NewYaotose(&pkg.Options{
				Pool:  e.Pool,
				Redis: e.Redis,
			}, &yapp.SubDependencies{
				SecretKey: intercept.LoadFunc[tdomain.Reroll](func() *tdomain.Reroll {
					return &tdomain.Reroll{
						CurrentSecretKey:  secretKey,
						PreviousSecretKey: secretKey[1:] + "a",
						Version:           "k2",
						UpdatedAt:         time.Now(),
						ExpiresAt:         time.Now().Add(720 * time.Hour).Unix(),
					}
				}),
				Currency: intercept.LoadFunc[tdomain.Currency](func() *tdomain.Currency {
					return &tdomain.Currency{
						Rate: map[string]float64{
							"EUR": 1.00,
						},
					}
				}),
				KafkaSync: intercept.KafkaFunc(func(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults {
					switch args[0] {
					case "blacklist", "success", "deformed-data":
						return kgo.ProduceResults{}
					default:
						var results kgo.ProduceResults
						for i := 0; i < len(rs); i++ {
							var value yaotosev1.Envelope

							r := rs[i]
							err := proto.Unmarshal(r.Value, &value)
							if err != nil {
								return kgo.ProduceResults{
									kgo.ProduceResult{
										Record: r,
										Err:    fmt.Errorf("failed to unmarshal cases opened record: %w", err),
									},
								}
							}

							caseID = value.CaseId

							payload, err := o.GetScenarioPayload(value.CaseId)
							if err != nil {
								return kgo.ProduceResults{
									kgo.ProduceResult{
										Record: r,
										Err:    fmt.Errorf("failed to match payload: %w", err),
									},
								}
							}

							record := &kgo.Record{
								Topic: "cases.closed",
								Key:   []byte("mock-1"),
								Value: payload,
							}

							if e.Kafka != nil {
								err = e.Kafka.ProduceSync(ctx, record).FirstErr()
								if err != nil {
									return kgo.ProduceResults{
										kgo.ProduceResult{
											Record: record,
											Err:    fmt.Errorf("failed to sync producer to cases.closed: %w", err),
										},
									}
								}
							}

							results = append(results, kgo.ProduceResult{
								Record: record,
							})
						}

						return results
					}
				}),
				EnginePath: "oumi",
			})

			// === PREPARE TSUBAKI ===
			tsubaki := tapp.NewTsubaki(&pkg.Options{
				Pool:  e.Pool,
				Redis: e.Redis,
				Kafka: e.Kafka,
			}, &tapp.SubDependencies{
				Currency: intercept.StoreFunc[tdomain.Currency](func(a *tdomain.Currency) {}),
				HttpClient: intercept.HttpFunc(func(req *http.Request) (*http.Response, error) {
					payload, err := sonic.Marshal([]tdomain.FrankfurterRate{
						{
							Date:  time.Now().String(),
							Base:  "EUR",
							Quote: "EUR",
							Rate:  1.00,
						},
					})
					return &http.Response{
						StatusCode: http.StatusOK,
						Header: http.Header{
							"Content-Type": []string{"application/json"},
						},
						Body: io.NopCloser(bytes.NewReader(payload)),
					}, err
				}),
				Reroll: intercept.StoreLoaderFunc[tdomain.Reroll]{
					OnCompareAndSwap: func(old, new *tdomain.Reroll) bool {
						return true
					},
					OnStore: func(a *tdomain.Reroll) {},
					OnLoad: func() *tdomain.Reroll {
						return &tdomain.Reroll{
							CurrentSecretKey:  secretKey,
							PreviousSecretKey: secretKey[1:] + "a",
							Version:           "k2",
							UpdatedAt:         time.Now(),
							ExpiresAt:         time.Now().Add(24 * time.Hour).Unix(),
						}
					},
				},
				CurrentOperation: &intercept.CurrentOperationFunc{
					OnFetchParameter: func(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error) {
						return "", nil
					},
					OnFormatParameter: func(name string) string {
						return name
					},
					OnPutParameter: func(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error {
						return nil
					},
				},
				SsmClient: &ssm.Client{},
				GrpcAddr:  "0.0.0.0:50052",
				SecretKey: secretKey,
			})

			// === PREPARE Azami ===

			azami := aapp.NewAzami(&aapp.SubDependencies{
				SecretKey: intercept.LoadFunc[tdomain.Reroll](func() *tdomain.Reroll {
					return &tdomain.Reroll{
						CurrentSecretKey: secretKey,
					}
				}),
			}, &pkg.Options{
				Pool:  e.Pool,
				Redis: e.Redis,
				Kafka: e.Kafka,
			})

			// === PICK SCENARIO ===

			payload, err := o.Run()()
			if err != nil {
				return fmt.Errorf("failed to prepare environment: %v", err)
			}

			_, requiresAzami := needAzami[args[0]]

			// === RUN SERVICES === 5

			g, errCtx := errgroup.WithContext(ctx)
			g.SetLimit(5)
			defer func() {
				cancel()
				if waitErr := g.Wait(); err == nil && waitErr != nil {
					err = waitErr
				}
			}()

			runSafely := func(name string, contx context.Context, s func(ctx context.Context)) (err error) {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("run %s service panic: %v", name, r)
					}
				}()
				s(contx)
				return err
			}

			g.Go(func() (err error) {
				return runSafely("yaotose", errCtx, yaotose.Run)
			})
			g.Go(func() error {
				return runSafely("tsubaki", errCtx, tsubaki.Run)
			})

			if requiresAzami {
				g.Go(func() error {
					return runSafely("azami", errCtx, azami.Run)
				})
			}

			// === SEND SCENARIO TO YAOTOSE ===

			yaotoseChan := make(chan []byte, 1)
			finish := make(chan struct{}, 1)

			httpClient := http.Client{
				Timeout: 10 * time.Second,
			}

			waitCtx, cancelWait := context.WithTimeout(errCtx, 5*time.Second)
			defer cancelWait()

			services := []string{"yaotose", "tsubaki", "azami", "oumi", "miko"}
			service := services[rand.Intn(len(services))]

			g.Go(func() error {
				for {
					healthReq, err := http.NewRequestWithContext(waitCtx, http.MethodGet, "http://localhost:8080/yaotose/health", nil)
					if err != nil {
						return fmt.Errorf("failed to create health check request: %v", err)
					}

					tick := time.NewTimer(500 * time.Millisecond)

					healthResp, err := httpClient.Do(healthReq)
					if err != nil {
						select {
						case <-waitCtx.Done():
							tick.Stop()
							return fmt.Errorf("timeout waiting for yaotose to be ready: %v", waitCtx.Err())
						case <-tick.C:
						}
					}

					if healthResp != nil {
						if healthResp.StatusCode != http.StatusOK {
							continue
						}
						_ = healthResp.Body.Close()
					} else {
						continue
					}

					break
				}

				req, err := http.NewRequestWithContext(errCtx, http.MethodPost, "http://localhost:8080/yaotose/incoming", bytes.NewReader(payload))
				if err != nil {
					return fmt.Errorf("failed to create http request for yaotose: %v", err)
				}
				req.Header.Set("Content-Type", "application/json")

				yaotoseResp, err := httpClient.Do(req)
				if err != nil {
					return fmt.Errorf("failed to get positive response from yaotose: %v", err)
				}
				defer func() { _ = yaotoseResp.Body.Close() }()

				yaotoseBytes, err := io.ReadAll(yaotoseResp.Body)
				if err != nil {
					return fmt.Errorf("failed to read yaotose response: %w", err)
				}

				if !requiresAzami {
					style := tui.NewColor(service)
					_, _ = fmt.Fprintln(os.Stdout, style.Render(fmt.Sprintf("%s successfully passed: %s", emoji[service], args[0])))
					_, _ = fmt.Fprintln(os.Stdout, style.Render("yaotose response:"))
					_, _ = fmt.Fprintln(os.Stdout, strings.TrimSpace(string(yaotoseBytes)))
					finish <- struct{}{}
				}

				yaotoseChan <- yaotoseBytes
				return nil
			})

			var yaotoseBytes []byte
			select {
			case <-finish:
				return nil
			case <-errCtx.Done():
				return errCtx.Err()
			case yaotoseBytes = <-yaotoseChan:
			}

			// === POLL RESPONSE FROM AZAMI ===

			azamiBody := make(chan io.ReadCloser, 1)

			g.Go(func() error {
				for {
					tick := time.NewTimer(500 * time.Millisecond)
					select {
					case <-errCtx.Done():
						tick.Stop()
						return errCtx.Err()
					case <-tick.C:
					}

					req, err := http.NewRequestWithContext(errCtx, http.MethodPost, "http://localhost:8081/azami/poll", nil)
					if err != nil {
						return fmt.Errorf("failed to create http request for azami: %v", err)
					}

					resp, err := httpClient.Do(req)
					if err != nil {
						return fmt.Errorf("failed to get positive response from azami: %v", err)
					}

					if resp.StatusCode == http.StatusNoContent {
						_ = resp.Body.Close()
						continue
					}
					if resp.StatusCode != http.StatusOK {
						_ = resp.Body.Close()
						return fmt.Errorf("azami poll returned status %s", resp.Status)
					}

					azamiBody <- resp.Body
					break
				}
				return nil
			})

			var azamiResponse io.ReadCloser
			select {
			case <-errCtx.Done():
				if err := g.Wait(); err != nil {
					return err
				}
				return errCtx.Err()
			case azamiResponse = <-azamiBody:
			}

			azamiBytes, err := io.ReadAll(azamiResponse)
			_ = azamiResponse.Close()
			if err != nil {
				return fmt.Errorf("failed to read azami response: %w", err)
			}

			var azamiCase azamiv1.AnalystCaseResponse

			if err := proto.Unmarshal(azamiBytes, &azamiCase); err != nil {
				_, _ = fmt.Fprintf(os.Stdout, "failed to unmarshal azami response: %v", err)
				return err
			}

			_, _ = fmt.Fprintln(os.Stdout, "\n"+tui.NewColor("yaotose").Render(fmt.Sprintf("%s yaotose response:", emoji["yaotose"])))
			_, _ = fmt.Fprintln(os.Stdout, strings.TrimSpace(string(yaotoseBytes)))
			_, _ = fmt.Fprintln(os.Stdout)

			_, _ = fmt.Fprintln(os.Stdout, "\n"+tui.NewColor("azami").Render(fmt.Sprintf("%s azami response:", emoji["azami"])))
			_, _ = fmt.Fprintln(os.Stdout, strings.TrimSpace(prototext.Format(&azamiCase)))

			scanner := bufio.NewScanner(os.Stdin)
			if scanner.Err() != nil {
				return fmt.Errorf("failed to get answer from user: %v", scanner.Err())
			}

			body, err := sonic.Marshal(map[string]string{
				"case_id": caseID,
			})
			if err != nil {
				return fmt.Errorf("failed to marshal approve payload: %v", err)
			}

			fianlFunc := func(direction string) error {
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://localhost:8081/azami/%s", direction), bytes.NewBuffer(body))
				if err != nil {
					return fmt.Errorf("failed to create http request for azami final decision: %v", err)
				}

				req.Header.Set("Content-Type", "application/json")

				resp, err := httpClient.Do(req)
				if err != nil {
					return fmt.Errorf("failed to get positive response from azami final decision: %v", err)
				}
				defer func() { _ = resp.Body.Close() }()

				if resp.StatusCode != http.StatusOK {
					return fmt.Errorf("azami final decision returned status %s", resp.Status)
				}

				finalAnswer, err := io.ReadAll(resp.Body)
				if err != nil {
					return fmt.Errorf("failed to read azami final decision response: %v", err)
				}
				color := "azami"
				if direction == "approve" {
					color = "yaotose"
				}
				_, _ = fmt.Fprintln(os.Stdout, "\n"+tui.NewColor(color).Render(fmt.Sprintf("User got %s: %s", direction+"d", strings.TrimSpace(string(finalAnswer)))))
				return nil
			}

			approveBox := tui.YaotoseBox().Render("[a] Approve")

			refuseBox := tui.AzamiBox().Render("[r] Refuse")

			_, _ = fmt.Fprintln(os.Stdout)
			_, _ = fmt.Fprintln(os.Stdout, lipgloss.JoinHorizontal(lipgloss.Top, approveBox, "  ", refuseBox))

			for {
				_, _ = fmt.Fprint(os.Stdout, "Choose [a/r]: ")

				if !scanner.Scan() {
					if err := scanner.Err(); err != nil {
						return fmt.Errorf("failed to Scan input: %w", err)
					}
					return fmt.Errorf("failed to Scan input")
				}

				switch scanner.Text() {
				case "a":
					if err := fianlFunc("approve"); err != nil {
						return fmt.Errorf("failed to approve the request: %v", err)
					}
					os.Exit(0)
					return nil
				case "r":
					if err := fianlFunc("refuse"); err != nil {
						return fmt.Errorf("failed to reject the request: %v", err)
					}
					os.Exit(0)
					return nil
				default:
					_, _ = fmt.Fprintln(os.Stdout, "Please, write 'a' to approve, or 'r' to reject")
				}
			}
		},
	}

	replicateCmd.Flags().BoolVarP(&dryRun, "dry-run", "d", false, "Explain the scenario without starting services or sending a payment")
	return replicateCmd
}
