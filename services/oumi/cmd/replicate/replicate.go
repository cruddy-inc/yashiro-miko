package replicate

import (
	aapp "azami/app"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	odomain "oumi/internal/domain"
	"oumi/internal/replicate"
	"pkg"
	"pkg/intercept"
	"pkg/parameter"
	"pkg/testenv"
	"time"
	tapp "tsubaki/app"
	tdomain "tsubaki/domain"
	yapp "yaotose/app"

	yaotosev1 "pkg/gen/yaotose/v1"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/bytedance/sonic"
	"github.com/spf13/cobra"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"
)

var payerRawIban = "IT53B872179390683191GCNOA8IO8NRL"
var payeeRawIban = "IT18B872178055764851K0IYGXXLUZ5R"
var secretKey = replicate.SecretGenerator()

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

var dryRun bool

func NewReplicateCmd() *cobra.Command {
	replicateCmd := &cobra.Command{
		Use:       "replicate",
		Short:     "Run yashiro-miko to replicate a fraud scenario",
		Long:      "Example of how yashiro-miko operates under various fraudlent scenarios",
		ValidArgs: []cobra.Completion{"success", "blacklist", "deformed-data", "account-takeover", "persuasion-based", "mule", "direct-prompt-injection", "undirect-prompt-injection", "identity", "rapid-drainage", "suspicious-foreign-jurisdiction", "contradictory-data"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRun {
				// Write smth based on which - will create a map to handle this later
			}

			ctx := context.Background()

			b := testenv.NewService(true, true, true, true)
			if args[0] == "success" || args[0] == "blacklist" {
				b = testenv.NewService(true, false, true, false)
			}
			if args[0] == "deformed-data" {
				b = testenv.NewService(false, false, false, false)
			}
			b.TestEnv(nil)
			e, err := testenv.NewEnv()
			if err != nil {
				return fmt.Errorf("failed to fetch temporary connections: %v", err)
			}

			// === PREPARE MOCK VALUES ===

			payerCS := replicate.NewServiceCrypto(payerRawIban, secretKey)
			payeeCS := replicate.NewServiceCrypto(payeeRawIban, secretKey)

			payerToken := payerCS.HMAC()
			payeeToken := payeeCS.HMAC()

			s := replicate.NewService(e.Pool, e.Redis, &replicate.Payer{
				PayerRawIban: payerRawIban,
				PayerToken:   payerToken,
			}, &replicate.Payee{
				PayeeRawIban: payeeRawIban,
				PayeeToken:   payeeToken,
			})

			s.Payer.PayerCustomerId, s.Payee.PayeeCustomerId = s.InsertCustomer(false)
			if _, ok := countryMismatchScenarios[args[0]]; ok {
				s.Payer.PayerCustomerId, s.Payee.PayeeCustomerId = s.InsertCustomer(true)
			}
			s.Payer.PayerAccountId, s.Payee.PayeeAccountId = s.InsertAccounts()

			o := odomain.NewOumi(args[0], s)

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

							payload, err := o.GetPayload()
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

							err = e.Kafka.ProduceSync(ctx, record).FirstErr()
							if err != nil {
								return kgo.ProduceResults{
									kgo.ProduceResult{
										Record: record,
										Err:    fmt.Errorf("failed to sync producer to cases.closed: %w", err),
									},
								}
							}

							results = append(results, kgo.ProduceResult{
								Record: record,
							})
						}

						return results
					}
				}),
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

			azami := aapp.NewAzami(&pkg.Options{
				Pool:  e.Pool,
				Redis: e.Redis,
				Kafka: e.Kafka,
			})

			// === RUN SERVICES ===
			yaotose.Run(ctx)
			tsubaki.Run(ctx)
			azami.Run(ctx)

			// === PICK SCENARIO ===

			payload, err := o.Run()()
			if err != nil {
				return fmt.Errorf("failed to prepare environment: %v", err)
			}

			// === SEND SCENARIO TO YAOTOSE ===

			req, err := http.NewRequest(http.MethodPost, "http://localhost:8080/yaotose/incoming", bytes.NewReader(payload))
			if err != nil {
				return fmt.Errorf("failed to create http request for yaotose: %v", err)
			}
			req.Header.Set("Content-Type", "application/json")

			httpClient := http.Client{
				Timeout: 10 * time.Second,
			}

			yaotoseResp, err := httpClient.Do(req)
			if err != nil {
				return fmt.Errorf("failed to get positive response from yaotose: %v", err)
			}
			yaotoseBytes, err := io.ReadAll(yaotoseResp.Body)
			if err != nil {
				return fmt.Errorf("failed to read yaotose response: %w", err)
			}
			defer yaotoseResp.Body.Close()
			// === POLL RESPONSE FROM AZAMI ===

			ctxShut, cancel := context.WithCancel(ctx)
			defer cancel()

			var body io.ReadCloser
			for {
				time.Sleep(500 * time.Millisecond)
				if err := ctxShut.Err(); err != nil {
					return ctxShut.Err()
				}
				req, err := http.NewRequest(http.MethodPost, "http://localhost:8081/azami/poll", nil)
				if err != nil {
					return fmt.Errorf("failed to create http request for azami: %v", err)
				}

				resp, err := httpClient.Do(req)
				if err != nil {
					return fmt.Errorf("failed to get positive response from azami: %v", err)
				}

				if resp.Body == nil {
					continue
				} else {
					body = resp.Body
					break
				}
			}

			azamiBytes, err := io.ReadAll(body)
			if err != nil {
				return fmt.Errorf("failed to read azami response: %w", err)
			}
			defer body.Close()

			fmt.Fprintf(os.Stdout, "yaotose response: %s", string(yaotoseBytes))
			fmt.Fprintf(os.Stdout, "azami response: %s", string(azamiBytes))

			scanner := bufio.NewScanner(os.Stdin)
			if scanner.Err() != nil {
				return fmt.Errorf("failed to get answer from user: %v", scanner.Err())
			}
			for {
				fmt.Printf("Do you want to approve or reject the request [a/r]:\n")

				if !scanner.Scan() {
					return fmt.Errorf("failed to Scan input")
				}

				switch scanner.Text() {
				case "a":
					fmt.Fprint(os.Stdout, "User got blocked")
					return nil
				case "r":
					fmt.Fprint(os.Stdout, "User got rejected")
				default:
					fmt.Fprintf(os.Stdout, "Please, write 'a' to approve, or 'r' to reject")
				}
			}
		},
	}

	return replicateCmd
}
