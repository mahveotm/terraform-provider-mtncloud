package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestBoostCacheOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"boost_cache", "Valkey01", "valkeyVersion", "Valkey", "9.1.4"})
}

func TestManagedDatabaseOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"managed_database", "MDBS001", "pgVersion", "17", "17"})
}

func TestMongoDBOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"mongodb", "MongoDBINST01", "mongodbVersion", "8.0", "8.0"})
}

func TestRabbitMQOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"rabbitmq", "MQS001", "rabbitmqVersion", "4.3.2", "4.3.2"})
}

func TestKafkaOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"kafka", "kaf01", "kafkaVersion", "4.3.1 (Recommended)", "4.3.1"})
}

func TestMySQLOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"mysql", "MySQLINST01", "mysqlVersion", "8.4 LTS", "8.4"})
}

func TestPostgreSQLOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"postgresql", "PoSQLINST01", "pgVersion", "18", "18"})
}

func TestMariaDBOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, false, orderFixture{"mariadb", "MariaDB2378", "mariadbVersion", "11.8 (Recommended)", "11.8"})
}

// These product and field names come from the catalog inventory, independently
// of the resource definitions. The mock uses synthetic project and order IDs.
type orderFixture struct {
	name, code, versionKey, label, value string
}

func TestWriteOnlyOrderWithMockAPI(t *testing.T) {
	testVMOrder(t, true, orderFixture{"postgresql", "PoSQLINST01", "pgVersion", "18", "18"})
}

func testVMOrder(t *testing.T, writeOnly bool, product orderFixture) {
	kind := "mtncloud_" + product.name + "_order"
	managed, mongo := product.name == "managed_database", product.name == "mongodb"
	rabbit, kafka := product.name == "rabbitmq", product.name == "kafka"
	messaging := rabbit || kafka
	disk := 20
	if kafka {
		disk = 100
	}
	database := product.name != "boost_cache" && !managed && !mongo && !messaging
	removeVM := database || mongo
	versionDependency := ""
	fields := `{"fieldName":"adminUsername","type":"text"},{"fieldName":"adminPassword","type":"password","required":true}`
	args := `valkey_version = "9.1.4"
 admin_username = "cacheadmin"
 admin_password_env = "MTN_CLOUD_BOOST_CACHE_PASSWORD_TEST"`
	envKey, env := "admin_password_env", "MTN_CLOUD_BOOST_CACHE_PASSWORD_TEST"
	ignore := []string{"valkey_version", "admin_username"}
	if managed || mongo || messaging {
		env = "MTN_CLOUD_" + strings.ToUpper(product.name) + "_PASSWORD_TEST"
		args = fmt.Sprintf(`version = %q
 admin_username = "dbadmin"
 admin_password_env = %q
 security_groups = ["app"]`, product.label, env)
		fields += `,{"fieldName":"securitygroups","type":"secGroup"}`
		ignore = []string{"version", "admin_username", "security_groups"}
		if managed {
			versionDependency = `,"dependsOnCode":"db_engine:postgres","visibleOnCode":"db_engine:postgres"`
			args += `
 engine = "postgres"
 node_count = 1`
			fields += `,{"id":13,"fieldName":"db_engine","type":"select"},{"fieldName":"no_nodes","type":"number"}`
			ignore = append(ignore, "engine", "node_count")
		} else if rabbit {
			versionDependency = `,"visibleOnCode":"msg_engine:rabbit","requireOnCode":"msg_engine:rabbit"`
			fields += `,{"id":13,"fieldName":"msg_engine","type":"select"},{"fieldName":"no_nodes","type":"number","required":true,"isLocked":true,"defaultValue":"1","minVal":1,"maxVal":3}`
		} else if mongo {
			args += `
 allowed_cidrs = ["10.0.0.0/24"]`
			fields += `,{"fieldName":"enableAuth","type":"checkbox"},{"fieldName":"requireSSL","type":"checkbox"},{"fieldName":"initReplicaSet","type":"checkbox"},{"fieldName":"autoSecurityUpdates","type":"checkbox"},{"fieldName":"hostCIDRs","type":"textarea"},{"id":13,"fieldName":"mongoUserRole","type":"select"}`
			ignore = append(ignore, "allowed_cidrs")
		}
	}
	if database {
		envKey, env = "database_password_env", "MTN_CLOUD_"+strings.ToUpper(product.name)+"_PASSWORD_TEST"
		fields = `{"fieldName":"dbName","type":"text"},{"fieldName":"dbUsername","type":"text"},
 {"fieldName":"dbPassword","type":"password"},{"fieldName":"hostCIDRs","type":"textarea","required":true,"defaultValue":"0.0.0.0/0"},
 {"fieldName":"makeUserDbOwner","type":"checkbox"},{"fieldName":"requireSSL","type":"checkbox"},
 {"fieldName":"useHostSSL","type":"checkbox"},{"fieldName":"autoSecurityUpdates","type":"checkbox"},
 {"fieldName":"passwordExpiryDays","type":"number"},{"fieldName":"securitygroups","type":"secGroup"}`
		args = fmt.Sprintf(`%s_version = %q
 database_name = "orders"
 database_user = "app"
 database_password_env = %q
 user_owns_database = true
 allowed_cidrs = ["10.1.0.2/32", "10.0.0.0/24"]
 password_expiry_days = 0
 security_groups = ["app"]
 data_volume_sizes_gb = [40]`, product.name, product.label, env)

		ignore = []string{product.name + "_version", "database_name", "database_user", "user_owns_database", "allowed_cidrs", "password_expiry_days", "security_groups", "data_volume_sizes_gb", "require_ssl", "use_host_ssl", "auto_security_updates"}
	}
	addr := kind + ".test"
	const secret = "Synthetic-Password-42!"
	t.Setenv("MTN_CLOUD_USERNAME", "")
	t.Setenv("MTN_CLOUD_PASSWORD", "")
	t.Setenv(env, secret)
	var posts atomic.Int32
	var changedNodes atomic.Bool
	var removed atomic.Bool
	mysql := product.name == "mysql"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.RawQuery, "Synthetic-Password") {
			t.Error("credential in query")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/apps":
			fmt.Fprint(w, `{"apps":[],"meta":{"total":0}}`)
		case "GET /api/apps/94":
			fmt.Fprint(w, `{"app":{"id":94,"name":"ordertest","status":"running","instances":[{"id":93}]}}`)
		case "GET /api/instances":
			fmt.Fprint(w, `{"instances":[]}`)
		case "GET /api/groups":
			fmt.Fprint(w, `{"meta":{"total":1},"groups":[{"id":1,"name":"site","cloudIds":[2]}]}`)
		case "GET /api/options/zonePools":
			fmt.Fprint(w, `{"data":[{"id":6,"name":"project","value":"pool-6"}]}`)
		case "GET /api/networks/10":
			fmt.Fprint(w, `{"network":{"id":10,"site":{"id":1},"zone":{"id":2},"zonePool":{"id":6},"active":true}}`)
		case "GET /api/catalog-item-types":
			fmt.Fprintf(w, `{"catalogItemTypes":[{"id":8,"name":"Service","code":%q,"enabled":true,"context":"appliance","type":"workflow"}]}`, product.code)
		case "GET /api/catalog/types/8":
			formFields := fields
			if changedNodes.Load() {
				formFields = strings.Replace(fields, `"defaultValue":"1"`, `"defaultValue":"3"`, 1)
			}
			fmt.Fprintf(w, `{"catalogItemType":{"id":8,"optionTypes":[
 {"fieldName":"group-vpn","type":"group"},{"fieldName":"cloud","type":"cloud"},
 {"fieldName":"resourcepool","type":"resourcePool"},{"fieldName":"name","type":"text"},
 {"id":11,"fieldName":"plan","type":"select","dependsOnCode":"resourcepool"},
 {"id":12,"fieldName":%q,"type":"select","noBlank":true%s},
 {"fieldName":"volumes","type":"diskManager"},{"fieldName":"networks","type":"networkManager"},
 %s
 ]}}`, product.versionKey, versionDependency, formFields)
		case "GET /api/options/zoneSecurityGroup":
			fmt.Fprint(w, `{"data":[{"id":2,"name":"app"},{"id":1,"name":"default"}]}`)
		case "GET /api/options/list":
			q := r.URL.Query()
			if q.Get("optionTypeId") == "11" && q.Get("resourcepool") == "pool-6" {
				fmt.Fprint(w, `{"data":[{"name":"small","value":5}]}`)
			} else if q.Get("optionTypeId") == "13" && managed {
				fmt.Fprint(w, `{"data":[{"name":"PostgreSQL","value":"postgres"}]}`)
			} else if q.Get("optionTypeId") == "13" && rabbit {
				fmt.Fprint(w, `{"data":[{"name":"RabbitMQ","value":"rabbit"}]}`)
			} else if q.Get("optionTypeId") == "13" && mongo {
				fmt.Fprint(w, `{"data":[{"name":"Reader","value":"read"}]}`)
			} else if q.Get("optionTypeId") == "12" {
				if (managed && q.Get("db_engine") != "postgres") || (rabbit && q.Get("msg_engine") != "rabbit") {
					t.Error("missing version dependency")
				}
				fmt.Fprintf(w, `{"data":[{"name":%q,"value":%q}]}`, product.label, product.value)
			} else {
				t.Error("unexpected option or placement")
			}
		case "POST /api/catalog/orders":
			posts.Add(1)
			var body struct {
				Order struct {
					Items []struct {
						Config struct {
							MessageEngine                                                string `json:"msg_engine"`
							RabbitMQVersion, KafkaVersion                                string
							Engine                                                       string `json:"db_engine"`
							Nodes                                                        int    `json:"no_nodes"`
							MongoDBVersion, EnableAuth, InitReplicaSet                   string
							MySQLVersion, PgVersion, MariaDBVersion                      string
							Plan                                                         int
							AdminPassword, ResourcePool                                  string
							DBName, DBUsername, DBPassword, HostCIDRs                    string
							MakeUserDbOwner, RequireSSL, UseHostSSL, AutoSecurityUpdates string
							PasswordExpiryDays                                           *int
							SecurityGroups                                               []struct{ ID int }
							Volumes                                                      []struct {
								RootVolume bool
								Size       int
							}
							Networks []struct {
								PrimaryInterface bool
								Network          struct{ ID string }
							}
						}
					}
				}
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Order.Items) != 1 {
				t.Error("invalid order")
				return
			}
			cfg := body.Order.Items[0].Config
			if database {
				versions := map[string]string{"mysqlVersion": cfg.MySQLVersion, "pgVersion": cfg.PgVersion, "mariadbVersion": cfg.MariaDBVersion}
				if versions[product.versionKey] != product.value {
					t.Error("wrong catalog version selector or value")
				}
				if cfg.DBPassword != secret || cfg.DBName != "orders" || cfg.DBUsername != "app" ||
					cfg.HostCIDRs != "10.0.0.0/24, 10.1.0.2/32" || cfg.MakeUserDbOwner != "on" || cfg.RequireSSL != "on" || cfg.UseHostSSL != "off" || cfg.AutoSecurityUpdates != "off" ||
					cfg.PasswordExpiryDays == nil || *cfg.PasswordExpiryDays != 0 || len(cfg.SecurityGroups) != 2 || cfg.SecurityGroups[0].ID != 1 || cfg.SecurityGroups[1].ID != 2 ||
					len(cfg.Volumes) != 2 || cfg.Volumes[1].RootVolume || cfg.Volumes[1].Size != 40 {
					t.Error("unexpected database order payload")
				}
			} else if cfg.AdminPassword != secret || len(cfg.Volumes) != 1 {
				t.Error("unexpected cache order payload")
			}
			if rabbit && (cfg.MessageEngine != "rabbit" || cfg.RabbitMQVersion != product.value || cfg.Nodes != 1) {
				t.Error("incorrect RabbitMQ engine, version or locked node count")
			}
			if kafka && (cfg.KafkaVersion != product.value || len(cfg.SecurityGroups) != 2 || cfg.Nodes != 0) {
				t.Error("incorrect Kafka options")
			}
			if managed && (cfg.Engine != "postgres" || cfg.PgVersion != "17" || cfg.Nodes != 1 || len(cfg.SecurityGroups) != 2) {
				t.Error("incorrect managed application order")
			}
			if mongo && (cfg.MongoDBVersion != "8.0" || cfg.EnableAuth != "on" || cfg.RequireSSL != "on" || cfg.InitReplicaSet != "off" || cfg.HostCIDRs != "10.0.0.0/24") {
				t.Error("unsafe MongoDB settings")
			}
			if cfg.Plan != 5 || cfg.ResourcePool != "pool-6" ||
				len(cfg.Volumes) == 0 || !cfg.Volumes[0].RootVolume || cfg.Volumes[0].Size != disk ||
				len(cfg.Networks) != 1 || !cfg.Networks[0].PrimaryInterface || cfg.Networks[0].Network.ID != "network-10" {
				t.Error("unexpected VM order payload")
			}
			fmt.Fprint(w, `{"order":{"items":[{"id":91}]}}`)
		case "GET /api/job-executions/92":
			if managed {
				fmt.Fprint(w, `{"jobExecution":{"id":92,"status":"success","process":{"status":"complete","appId":94}}}`)
				return
			}
			fmt.Fprint(w, `{"jobExecution":{"id":92,"status":"success","process":{"status":"complete","instanceId":93,"events":[{"status":"complete","output":"{\"success\":true,\"config\":{\"success\":false}}"}]}}}`)
		case "DELETE /api/instances/93":
			if !removeVM || removed.Swap(true) {
				t.Error("unexpected VM delete")
			}
			fmt.Fprint(w, `{"success":true}`)
		case "GET /api/instances/93":
			if removed.Load() {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"instance":{"id":93,"containers":[42],"name":"ordertest","status":"running","cloud":{"id":2},"config":{"resourcePoolId":"pool-6"},"interfaces":[{"network":{"id":10}}]}}`)
		case "GET /api/catalog/items/91":
			fmt.Fprintf(w, `{"item":{"id":91,"type":{"id":8,"code":%q,"name":"Service"},"status":"ORDERED","execution":{"id":92,"status":"success"}}}`, product.code)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	config := fmt.Sprintf(`
provider "mtncloud" {
 url = %q
 token = "test"
}
resource %q "test" {
 name = "ordertest"
 group = "site"
 resource_pool = "project"
 cloud_id = 2
 network_id = 10
 plan = "small"
 root_volume_size_gb = %d
 %s
 allow_forget = false
}
`, server.URL, kind, disk, args)
	tc := resource.TestCase{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories}
	var steps []resource.TestStep
	if writeOnly {
		tc.TerraformVersionChecks = []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)}
		t.Setenv(env, "")
		config = strings.Replace(config, fmt.Sprintf("%s = %q", envKey, env), fmt.Sprintf("database_password_wo = %q", secret), 1)
	}
	if mysql {
		steps = []resource.TestStep{
			{Config: strings.Replace(config, "10.0.0.0/24", "0.0.0.0/0", 1), PlanOnly: true, ExpectError: regexp.MustCompile("Invalid MySQL client network")},
			{Config: strings.Replace(config, env, "MTN_CLOUD_MYSQL_PASSWORD_MISSING", 1), PlanOnly: true, ExpectError: regexp.MustCompile("set the MySQL password environment variable")},
		}
		t.Setenv("MTN_CLOUD_MYSQL_PASSWORD_MISSING", "")
	}
	if product.name == "boost_cache" {
		guarded := strings.Replace(config, " url =", " require_verified_catalog_price = true\n url =", 1)
		steps = append(steps, resource.TestStep{Config: guarded, PlanOnly: true, ExpectError: regexp.MustCompile("blocked by require_verified_catalog_price")})
	}
	if product.name == "postgresql" && !writeOnly {
		steps = append(steps, resource.TestStep{Config: strings.Replace(config, env, "MTN_CLOUD_MYSQL_PASSWORD_TEST", 1), PlanOnly: true, ExpectError: regexp.MustCompile("use MTN_CLOUD_POSTGRESQL_PASSWORD")})
	}
	if product.name == "mariadb" {
		steps = append(steps, resource.TestStep{Config: strings.Replace(config, product.label, "unlisted", 1), PlanOnly: true, ExpectError: regexp.MustCompile("mariadbVersion is unavailable")})
	}
	if mongo {
		steps = append(steps, resource.TestStep{Config: strings.Replace(config, "10.0.0.0/24", "0.0.0.0/0", 1), PlanOnly: true, ExpectError: regexp.MustCompile("allowed_cidrs must contain")})
	}
	if database && !mysql {
		steps = append(steps, resource.TestStep{Config: strings.Replace(config, "allow_forget = false", "delete_instance_id = 93", 1), PlanOnly: true, ExpectError: regexp.MustCompile("delete_instance_id cannot be set at creation")})
	}
	if rabbit {
		changedNodes.Store(true)
		steps = append(steps, resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile("locked to 1")})
	}
	if kafka {
		steps = append(steps, resource.TestStep{Config: strings.Replace(config, "root_volume_size_gb = 100", "root_volume_size_gb = 99", 1), PlanOnly: true, ExpectError: regexp.MustCompile("at least 100")})
	}
	status := "running"
	identity := resource.TestCheckResourceAttr(addr, "instance_id", "93")
	if managed {
		identity = resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(addr, "app_id", "94"), resource.TestCheckResourceAttr(addr, "instance_ids.0", "93"), resource.TestCheckNoResourceAttr(addr, "instance_id"))
	}
	if messaging {
		status = "unverified"
		identity = resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(addr, "creation_execution_id", "92"), resource.TestCheckNoResourceAttr(addr, "instance_id"))
	}
	checkSource := resource.TestCheckResourceAttr(addr, envKey, env)
	if writeOnly {
		checkSource = resource.TestCheckNoResourceAttr(addr, "database_password_wo")
	}
	steps = append(steps, []resource.TestStep{
		{Config: config, PreConfig: func() { changedNodes.Store(false) }, Check: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(addr, "id", "91"), identity,
			resource.TestCheckResourceAttr(addr, "execution_status", "success"),
			resource.TestCheckResourceAttr(addr, "provisioning_status", status),
			checkSource,
			resource.TestCheckNoResourceAttr(addr, "database_password"),
		)},
		{Config: strings.Replace(config, "ordertest", "newname", 1), PlanOnly: true, ExpectError: regexp.MustCompile("Immutable .* order")},
		{ResourceName: addr, ImportState: true, ImportStateId: "91", ImportStateVerify: true, ImportStateVerifyIgnore: append(ignore, "creation_instance_id", "creation_execution_id", "name", "group", "resource_pool", "cloud_id", "network_id", "plan", "root_volume_size_gb", envKey, "allow_forget")},
		{Config: strings.Replace(config, "allow_forget = false", "allow_forget = true", 1)},
	}...)
	if messaging {
		pos := len(steps) - 1
		steps = append(steps[:pos], resource.TestStep{Config: config, Destroy: true, PlanOnly: true, ExpectError: regexp.MustCompile("order protected")}, steps[pos])
	}
	if removeVM {
		steps[len(steps)-1].Config = strings.Replace(config, "allow_forget = false", "delete_instance_id = 93", 1)
	}
	tc.Steps = steps
	resource.UnitTest(t, tc)
	if removed.Load() != removeVM {
		t.Fatal("VM retention mismatch")
	}
	if posts.Load() != 1 {
		t.Fatalf("expected one submission, got %d", posts.Load())
	}
}
