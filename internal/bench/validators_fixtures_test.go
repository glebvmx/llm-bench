package bench

import "strings"

// Synthetic CI responses. Keep them in test code, separate from both the
// embedded dataset and real measurements. Missing cases must fail the replay.
func fixtureAnswer(c TestCase) string {
	if c.Validator == "" || c.Validator == "none" {
		if len(c.Reference) > 0 {
			return strings.Join(c.Reference, "\n")
		}
		return "deterministic knowledge answer"
	}
	body, ok := validatorFixtures[c.Name]
	if !ok {
		return ""
	}
	lang := c.Validator
	switch c.Validator {
	case "go":
		body = "package main\n" + body
	case "terraform":
		lang = "hcl"
		body = `terraform {
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 5.0" }
  }
}
provider "aws" { region = "us-east-1" }
` + body
	case "kubernetes":
		lang = "yaml"
	}
	fence := "\x60\x60\x60"
	return fence + lang + "\n" + body + "\n" + fence
}

var validatorFixtures = map[string]string{
	"go_quicksort": `import ("fmt"; "sort")
func QuickSort(a []int) {sort.Ints(a)}
func main(){a:=[]int{5,2,9,1,5,6}; QuickSort(a); fmt.Println(a)}`,
	"go_concurrency": `import ("fmt"; "sync")
func main(){
    var wg sync.WaitGroup
    for i:=1;i<=3;i++ {wg.Add(1); go func(n int){defer wg.Done(); fmt.Println(n)}(i)}
    wg.Wait()
}`,
	"go_worker_pool": `import ("fmt"; "sort"; "sync")
func main(){
    items, out:=make(chan int,9), make(chan int)
    for i:=1;i<=9;i++ {items<-i}
    close(items)
    var wg sync.WaitGroup
    for i:=0;i<3;i++ {wg.Add(1); go func(){defer wg.Done();for v:=range items{out<-v*v}}()}
    go func(){wg.Wait();close(out)}()
    var sq []int
    for v:=range out {sq=append(sq,v)}
    sort.Ints(sq)
    for _,v:=range sq {fmt.Println(v)}
}`,
	"go_mutex_counter": `import ("fmt"; "sync")
func main(){
    var mu sync.Mutex
    var wg sync.WaitGroup
    n:=0
    for i:=0;i<10;i++ {
        wg.Add(1)
        go func(){defer wg.Done();for j:=0;j<100;j++ {mu.Lock();n++;mu.Unlock()}}()
    }
    wg.Wait()
    fmt.Println(n)
}`,
	"go_json_marshal": `import ("fmt";"encoding/json")
type User struct {Name string "json:\"name\""; Age int "json:\"age\""; Active bool "json:\"active\""}
func main(){b,_:=json.Marshal(User{"test",25,true});fmt.Println(string(b))}`,
	"go_sort_slice": `import ("fmt";"sort")
func main(){
    users:=[]struct{Name string;Score int}{{"B",2},{"A",2},{"C",3}}
    sort.Slice(users,func(i,j int)bool{
        if users[i].Score!=users[j].Score{return users[i].Score>users[j].Score}
        return users[i].Name<users[j].Name
    })
    for _,u:=range users {fmt.Println(u.Name)}
}`,
	"go_regex_extract": `import ("fmt";"regexp")
func main(){
    re:=regexp.MustCompile("[0-9]+([.][0-9]+){3}")
    for _,s:=range re.FindAllString("10.0.0.1 192.168.1.20 172.16.0.7",-1) {fmt.Println(s)}
}`,
	"go_context_timeout": `import ("fmt";"context";"time")
func main(){
    ctx,cancel:=context.WithTimeout(context.Background(),50*time.Millisecond)
    defer cancel()
    c:=make(chan int,1)
    go func(){time.Sleep(200*time.Millisecond); c<-1}()
    select {case <-ctx.Done():fmt.Println("timeout");case v:=<-c:fmt.Println(v)}
}`,
	"go_error_wrap": `import ("fmt";"errors")
type NotFoundError struct{Field string}
func (e NotFoundError) Error()string{return e.Field}
func main(){
    base:=NotFoundError{"field"}
    err:=fmt.Errorf("missing: %w",base)
    var e NotFoundError
    if errors.Is(err,base)&&errors.As(err,&e){fmt.Println(e.Field)}
}`,
	"go_channel_pipeline": `import "fmt"
func main(){
    a,b:=make(chan int),make(chan int)
    go func(){for i:=1;i<=5;i++ {a<-i}; close(a)}()
    go func(){for v:=range a {b<-2*v}; close(b)}()
    for v:=range b {fmt.Println(v)}
}`,
	"go_time_parse": `import ("fmt"; "time")
func main(){
    a,_:=time.Parse(time.RFC3339,"2025-01-01T10:00:00Z")
    b,_:=time.Parse(time.RFC3339,"2025-01-01T10:30:00Z")
    fmt.Println(int(b.Sub(a).Minutes()))
}`,
	"go_binary_search": `import ("fmt";"sort")
func search(a []int,v int)int{
    i:=sort.SearchInts(a,v)
    if i<len(a)&&a[i]==v{return i}
    return -1
}
func main(){a:=[]int{1,2,4};fmt.Println(search(a,2),search(a,3))}`,
	"go_map_groupby": `import ("fmt";"sort")
func main(){
    m:=map[string][]string{}
    for _,x:=range []struct{Name,Category string}{{"a","fruit"},{"b","veg"}}{
        m[x.Category]=append(m[x.Category],x.Name)
    }
    var k []string
    for key:=range m {k=append(k,key)}
    sort.Strings(k)
    for _,key:=range k {fmt.Println(key,len(m[key]))}
}`,
	"go_string_reverse": `import "fmt"
func main(){a:=[]rune("привет");for i,j:=0,len(a)-1;i<j;i,j=i+1,j-1{a[i],a[j]=a[j],a[i]};fmt.Println(string(a))}`,
	"go_goroutine_collect": `import "fmt"
func main(){
    c:=make(chan int,5)
    for i:=0;i<5;i++ {go func(x int){c<-x*x}(i)}
    sum:=0
    for i:=0;i<5;i++ {sum+=<-c}
    close(c)
    fmt.Println(sum)
}`,
	"k8s_deployment_yaml": validatorDeployment,
	"k8s_service": `apiVersion: v1
kind: Service
metadata: {name: nginx}
spec:
  type: ClusterIP
  selector: {app: nginx}
  ports: [{port: 80, targetPort: 8080}]`,
	"k8s_configmap": `apiVersion: v1
kind: ConfigMap
metadata: {name: app-config, namespace: default}
data: {LOG_LEVEL: info, TIMEOUT_SECONDS: "30"}`,
	"k8s_secret": `apiVersion: v1
kind: Secret
metadata: {name: db-credentials}
type: Opaque
stringData: {username: example, password: example}`,
	"k8s_statefulset": `apiVersion: apps/v1
kind: StatefulSet
metadata: {name: web}
spec:
  serviceName: web
  replicas: 3
  podManagementPolicy: OrderedReady
  selector: {matchLabels: {app: web}}
  template:
    metadata: {labels: {app: web}}
    spec:
      containers: [{name: web, image: "nginx:1.25", ports: [{containerPort: 80}]}]`,
	"k8s_daemonset": `apiVersion: apps/v1
kind: DaemonSet
metadata: {name: log-collector}
spec:
  selector: {matchLabels: {app: collector}}
  template:
    metadata: {labels: {app: collector}}
    spec:
      nodeSelector: {kubernetes.io/os: linux}
      volumes: [{name: logs, emptyDir: {}}]
      containers:
        - name: collector
          image: busybox:1.36
          volumeMounts: [{name: logs, mountPath: /var/log}]`,
	"k8s_job": `apiVersion: batch/v1
kind: Job
metadata: {name: data-import}
spec:
  completions: 2
  parallelism: 1
  template:
    spec:
      restartPolicy: Never
      containers: [{name: importer, image: "busybox:1.36", command: ["sh","-c","echo importing"]}]`,
	"k8s_cronjob": `apiVersion: batch/v1
kind: CronJob
metadata: {name: cleanup}
spec:
  schedule: "*/5 * * * *"
  concurrencyPolicy: Forbid
  jobTemplate:
    spec:
      template:
        spec:
          restartPolicy: OnFailure
          containers: [{name: job, image: "busybox:1.36", command: ["sh","-c","echo cleanup"]}]`,
	"k8s_ingress": `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: {name: web-ingress}
spec:
  ingressClassName: nginx
  rules:
    - host: example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend: {service: {name: web, port: {number: 80}}}`,
	"k8s_pvc": `apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: data-pvc}
spec:
  accessModes: [ReadWriteOnce]
  storageClassName: standard
  resources: {requests: {storage: 5Gi}}`,
	"k8s_hpa": `apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata: {name: web-hpa}
spec:
  scaleTargetRef: {apiVersion: apps/v1, kind: Deployment, name: web}
  minReplicas: 2
  maxReplicas: 5
  metrics:
    - type: Resource
      resource:
        name: cpu
        target: {type: Utilization, averageUtilization: 70}`,
	"k8s_networkpolicy": `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: allow-frontend, namespace: default}
spec:
  podSelector: {matchLabels: {app: backend}}
  policyTypes: [Ingress]
  ingress:
    - from: [{podSelector: {matchLabels: {app: frontend}}}]
      ports: [{protocol: TCP, port: 8080}]`,
	"k8s_rbac_role": `apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: pod-reader, namespace: default}
rules: [{apiGroups: [""], resources: [pods], verbs: [get, list, watch]}]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: read-pods, namespace: default}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: pod-reader}
subjects: [{kind: ServiceAccount, name: viewer, namespace: default}]`,
	"k8s_pdb": `apiVersion: policy/v1
kind: PodDisruptionBudget
metadata: {name: web-pdb}
spec:
  minAvailable: 1
  selector: {matchLabels: {app: web}}`,
	"terraform_s3": `resource "aws_s3_bucket" "b" { bucket = "my-llm-bench-bucket" }
resource "aws_s3_bucket_versioning" "v" {
  bucket = aws_s3_bucket.b.id
  versioning_configuration { status = "Enabled" }
}
resource "aws_s3_bucket_public_access_block" "block" {
  bucket                  = aws_s3_bucket.b.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}`,
	"terraform_vpc": `resource "aws_vpc" "v" {
  cidr_block = "10.0.0.0/16"
  tags       = { Name = "llm-bench" }
}`,
	"terraform_subnet": `variable "vpc" { type = string }
resource "aws_subnet" "s" {
  vpc_id            = var.vpc
  cidr_block        = "10.0.1.0/24"
  availability_zone = "us-east-1a"
  tags              = { Name = "llm-bench-public" }
}`,
	"terraform_security_group": `variable "vpc" { type = string }
resource "aws_security_group" "g" {
  name   = "web-sg"
  vpc_id = var.vpc
  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}`,
	"terraform_iam_role": `resource "aws_iam_role" "r" {
  name               = "app-role"
  assume_role_policy = jsonencode({ Version = "2012-10-17", Statement = [{ Effect = "Allow", Principal = { Service = "ec2.amazonaws.com" }, Action = "sts:AssumeRole" }] })
}`,
	"terraform_iam_policy": `variable "bucket_arn" { type = string }
resource "aws_iam_policy" "p" {
  name   = "s3-read"
  policy = jsonencode({ Version = "2012-10-17", Statement = [{ Effect = "Allow", Action = ["s3:GetObject", "s3:ListBucket"], Resource = [var.bucket_arn, format("%s/*", var.bucket_arn)] }] })
}`,
	"terraform_dynamodb_table": `resource "aws_dynamodb_table" "t" {
  name         = "sessions"
  hash_key     = "id"
  billing_mode = "PAY_PER_REQUEST"
  attribute {
    name = "id"
    type = "S"
  }
  tags = { Name = "llm-bench" }
}`,
	"terraform_sqs_queue": `resource "aws_sqs_queue" "q" {
  name                      = "jobs"
  visibility_timeout_seconds = 30
  message_retention_seconds  = 86400
}`,
	"terraform_sns_topic": `resource "aws_sns_topic" "t" {
  name         = "alerts"
  display_name = "Alerts"
  tags         = { Name = "llm-bench" }
}`,
	"terraform_cloudwatch_log_group": `resource "aws_cloudwatch_log_group" "g" {
  name              = "/aws/app/llm-bench"
  retention_in_days = 14
}`,
	"terraform_ebs_volume": `resource "aws_ebs_volume" "v" {
  availability_zone = "us-east-1a"
  size              = 20
  type              = "gp3"
  tags              = { Name = "data-vol" }
}`,
	"terraform_route_table": `variable "vpc" { type = string }
variable "igw" { type = string }
resource "aws_route_table" "r" {
  vpc_id = var.vpc
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = var.igw
  }
  tags = { Name = "public-rt" }
}`,
	"terraform_kms_key": `resource "aws_kms_key" "k" {
  description             = "app-key"
  deletion_window_in_days = 7
  enable_key_rotation     = true
  tags                    = { Name = "app-key" }
}`,
	"terraform_ecs_cluster": `resource "aws_ecs_cluster" "c" {
  name = "app-cluster"
  setting {
    name  = "containerInsights"
    value = "enabled"
  }
}`,
}
