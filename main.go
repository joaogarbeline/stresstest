package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type Result struct {
	StatusCode int
	Err        error
}

func worker(url string, jobs <-chan struct{}, results chan<- Result, wg *sync.WaitGroup) {
	defer wg.Done()
	client := &http.Client{
		Timeout: 30 * time.Second,
	}
	for range jobs {
		resp, err := client.Get(url)
		if err != nil {
			results <- Result{StatusCode: 0, Err: err}
			continue
		}
		resp.Body.Close()
		results <- Result{StatusCode: resp.StatusCode}
	}
}

func main() {
	url := flag.String("url", "", "URL do serviço a ser testado (obrigatório)")
	requests := flag.Int("requests", 0, "Número total de requisições (obrigatório)")
	concurrency := flag.Int("concurrency", 1, "Número de chamadas simultâneas (padrão: 1)")
	flag.Parse()

	if *url == "" {
		fmt.Fprintln(os.Stderr, "Erro: --url é obrigatório")
		flag.Usage()
		os.Exit(1)
	}
	if *requests <= 0 {
		fmt.Fprintln(os.Stderr, "Erro: --requests deve ser maior que 0")
		flag.Usage()
		os.Exit(1)
	}
	if *concurrency <= 0 {
		fmt.Fprintln(os.Stderr, "Erro: --concurrency deve ser maior que 0")
		flag.Usage()
		os.Exit(1)
	}

	fmt.Printf("\n🚀 Iniciando teste de carga\n")
	fmt.Printf("   URL         : %s\n", *url)
	fmt.Printf("   Requisições : %d\n", *requests)
	fmt.Printf("   Concorrência: %d\n\n", *concurrency)

	jobs := make(chan struct{}, *requests)
	results := make(chan Result, *requests)

	var wg sync.WaitGroup
	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go worker(*url, jobs, results, &wg)
	}

	start := time.Now()

	for i := 0; i < *requests; i++ {
		jobs <- struct{}{}
	}
	close(jobs)

	// Collect results as workers finish
	go func() {
		wg.Wait()
		close(results)
	}()

	statusCounts := make(map[int]int)
	totalRequests := 0
	errorCount := 0

	for r := range results {
		totalRequests++
		if r.Err != nil {
			errorCount++
			statusCounts[0]++
		} else {
			statusCounts[r.StatusCode]++
		}
	}

	elapsed := time.Since(start)

	// ── Report ──────────────────────────────────────────────────────────
	fmt.Println("========================================")
	fmt.Println("         RELATÓRIO DE EXECUÇÃO          ")
	fmt.Println("========================================")
	fmt.Printf("Tempo total de execução : %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("Total de requisições    : %d\n", totalRequests)
	fmt.Printf("Requisições com HTTP 200: %d\n", statusCounts[200])

	if errorCount > 0 {
		fmt.Printf("Erros de conexão        : %d\n", errorCount)
	}

	// Print other status codes sorted
	var codes []int
	for code := range statusCounts {
		if code != 200 && code != 0 {
			codes = append(codes, code)
		}
	}
	sort.Ints(codes)

	if len(codes) > 0 {
		fmt.Println("\nDistribuição de outros status HTTP:")
		for _, code := range codes {
			fmt.Printf("  HTTP %d : %d requisição(ões)\n", code, statusCounts[code])
		}
	}
	fmt.Println("========================================")
}
