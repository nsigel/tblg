package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nsigel/tblg/internal/api"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "tblg:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		usage(stderr)
		return flag.ErrHelp
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		usage(stdout)
		return nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintln(stdout, version)
		return nil
	}

	httpClient := &http.Client{Timeout: 20 * time.Second}
	baseURL := os.Getenv("TBLG_BASE_URL")
	client, err := api.NewClient(httpClient, baseURL, api.WithAuthToken(os.Getenv("TBLG_AUTH_TOKEN")))
	if err != nil {
		return err
	}

	var result json.RawMessage
	switch args[0] {
	case "search":
		result, err = search(ctx, client, args[1:], stderr)
	case "store":
		result, err = store(ctx, client, args[1:], stderr)
	case "items":
		result, err = items(ctx, client, args[1:], stderr)
	case "images":
		result, err = images(ctx, client, args[1:], stderr)
	case "reviews":
		result, err = reviews(ctx, client, args[1:], stderr)
	default:
		return fmt.Errorf("unknown command %q; run 'tblg help'", args[0])
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	return writeJSON(stdout, result)
}

func search(ctx context.Context, client *api.Client, args []string, stderr io.Writer) (json.RawMessage, error) {
	fs := newFlags("search", stderr)
	area := fs.String("area", "", "area name, in Japanese")
	sort := fs.String("sort", "default", "default|score|new|distance|reservations|access")
	page := fs.Int("page", 1, "result page")
	lat := fs.Float64("lat", 0, "latitude")
	lon := fs.Float64("lon", 0, "longitude")
	radius := fs.Float64("radius", 0, "radius in km")
	meal := fs.String("meal", "", "lunch|dinner")
	minBudget := fs.Int("min-budget", 0, "minimum budget in yen")
	maxBudget := fs.Int("max-budget", 0, "maximum budget in yen")
	openNow := fs.Bool("open-now", false, "open now")
	openSunday := fs.Bool("open-sunday", false, "open on Sunday")
	parking := fs.Bool("parking", false, "has parking")
	reservable := fs.Bool("reservable", false, "accepts reservations")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() == 0 {
		return nil, errors.New("search query is required")
	}
	if *page < 1 {
		return nil, errors.New("--page must be at least 1")
	}
	query := strings.Join(fs.Args(), " ")
	if *area != "" {
		query = strings.TrimSpace(*area + " " + query)
	}
	sortValue, ok := map[string]string{
		"default": "defaultMode", "score": "totalRanking", "new": "newOpen", "distance": "distance",
		"reservations": "reservationRanking", "access": "accessRanking",
	}[*sort]
	if !ok {
		return nil, fmt.Errorf("invalid --sort %q", *sort)
	}
	values := url.Values{
		"free_keyword":             {query},
		"free_keyword_search_mode": {"defaultMode"},
		"sort_mode":                {sortValue},
		"page":                     {strconv.Itoa(*page)},
	}
	if *sort == "score" {
		values.Set("change_sort_flg", "1")
	}
	if *area != "" {
		values.Set("selected_area_keyword", *area)
	}
	coordinateFlags := flagsSet(fs, "lat", "lon", "radius")
	latSet, lonSet, radiusSet := coordinateFlags[0], coordinateFlags[1], coordinateFlags[2]
	coords := latSet || lonSet || radiusSet
	if coords {
		if !latSet || !lonSet || !radiusSet || *radius <= 0 {
			return nil, errors.New("--lat, --lon, and a positive --radius must be used together")
		}
		if *area != "" {
			return nil, errors.New("--area cannot be combined with --lat/--lon/--radius")
		}
		if *lat < -90 || *lat > 90 {
			return nil, errors.New("--lat must be between -90 and 90")
		}
		if *lon < -180 || *lon > 180 {
			return nil, errors.New("--lon must be between -180 and 180")
		}
		values.Set("latitude", strconv.FormatFloat(*lat, 'f', -1, 64))
		values.Set("longitude", strconv.FormatFloat(*lon, 'f', -1, 64))
		values.Set("current_latitude", strconv.FormatFloat(*lat, 'f', -1, 64))
		values.Set("current_longitude", strconv.FormatFloat(*lon, 'f', -1, 64))
		values.Set("range", strconv.FormatFloat(*radius, 'f', -1, 64))
	}
	if *meal != "" {
		if *meal != "lunch" && *meal != "dinner" {
			return nil, errors.New("--meal must be lunch or dinner")
		}
		values.Set("cost_timezone_type", *meal)
	}
	if *minBudget != 0 || *maxBudget != 0 {
		if *meal == "" {
			return nil, errors.New("--min-budget/--max-budget require --meal")
		}
		if *minBudget != 0 {
			v, err := budgetValue(*minBudget)
			if err != nil {
				return nil, fmt.Errorf("--min-budget: %w", err)
			}
			values.Set("low_cost_type", v)
		}
		if *maxBudget != 0 {
			v, err := budgetValue(*maxBudget)
			if err != nil {
				return nil, fmt.Errorf("--max-budget: %w", err)
			}
			values.Set("high_cost_type", v)
		}
		if *minBudget != 0 && *maxBudget != 0 && *minBudget > *maxBudget {
			return nil, errors.New("--min-budget cannot exceed --max-budget")
		}
	}
	if *openNow {
		values.Set("business_hour_type", "openNow")
	}
	if *openSunday {
		values.Set("open_on_sunday_flg", "1")
	}
	if *parking {
		values.Set("parking_flg", "1")
	}
	if *reservable {
		values.Set("reservation_type", "available")
	}
	raw, err := client.Get(ctx, "restaurant/search", values)
	if err != nil {
		return nil, err
	}
	if *sort == "score" {
		var response struct {
			SearchedCondition struct {
				SortMode string `json:"sort_mode"`
			} `json:"searched_condition"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			return nil, fmt.Errorf("verify score sort: %w", err)
		}
		if response.SearchedCondition.SortMode != "totalRanking" {
			return nil, errors.New("Tabelog rejected score sorting; set TBLG_AUTH_TOKEN from a Tabelog Premium app session")
		}
	}
	return raw, nil
}

func store(ctx context.Context, client *api.Client, args []string, stderr io.Writer) (json.RawMessage, error) {
	fs := newFlags("store", stderr)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	id, err := oneID(fs.Args())
	if err != nil {
		return nil, err
	}
	return client.Get(ctx, "restaurant_detail/show", url.Values{"restaurant_id": {id}, "new_photo_sort_flg": {"true"}})
}

func items(ctx context.Context, client *api.Client, args []string, stderr io.Writer) (json.RawMessage, error) {
	fs := newFlags("items", stderr)
	typeName := fs.String("type", "all", "all|food|drink|lunch|course")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if !oneOf(*typeName, "all", "food", "drink", "lunch", "course") {
		return nil, fmt.Errorf("invalid --type %q", *typeName)
	}
	id, err := oneID(fs.Args())
	if err != nil {
		return nil, err
	}
	raw, err := client.Get(ctx, "restaurant_detail/menu_list", url.Values{"restaurant_id": {id}})
	if err != nil || *typeName == "all" {
		return raw, err
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	var menuList []map[string]any
	if err := json.Unmarshal(obj["menu_list"], &menuList); err != nil {
		return nil, err
	}
	if *typeName == "course" {
		obj["menu_list"] = json.RawMessage("[]")
	} else {
		filtered := menuList[:0]
		for _, item := range menuList {
			if item["menu_type"] == *typeName {
				filtered = append(filtered, item)
			}
		}
		obj["menu_list"], _ = json.Marshal(filtered)
		obj["plan_list"] = json.RawMessage("[]")
	}
	return json.Marshal(obj)
}

func images(ctx context.Context, client *api.Client, args []string, stderr io.Writer) (json.RawMessage, error) {
	fs := newFlags("images", stderr)
	typeName := fs.String("type", "", "food|drink|interior|exterior|menu|other")
	mode := fs.String("mode", "", "user|owner")
	page := fs.Int("page", 1, "result page")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if *typeName != "" && !oneOf(*typeName, "food", "drink", "interior", "exterior", "menu", "other") {
		return nil, fmt.Errorf("invalid --type %q", *typeName)
	}
	if *mode != "" && !oneOf(*mode, "user", "owner") {
		return nil, fmt.Errorf("invalid --mode %q", *mode)
	}
	if *page < 1 {
		return nil, errors.New("--page must be at least 1")
	}
	id, err := oneID(fs.Args())
	if err != nil {
		return nil, err
	}
	values := url.Values{"restaurant_id": {id}, "page": {strconv.Itoa(*page)}, "new_photo_sort_flg": {"true"}}
	if *typeName != "" {
		values.Set("photo_type", *typeName)
	}
	if *mode != "" {
		values.Set("mode", *mode)
	}
	return client.Get(ctx, "restaurant_detail/photo_list", values)
}

func reviews(ctx context.Context, client *api.Client, args []string, stderr io.Writer) (json.RawMessage, error) {
	fs := newFlags("reviews", stderr)
	sort := fs.String("sort", "default", "default|visit|likes")
	use := fs.String("use", "", "dinner|lunch|takeout|delivery|other")
	keyword := fs.String("keyword", "", "filter review text")
	page := fs.Int("page", 1, "result page")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	sortValue, ok := map[string]string{"default": "defaultMode", "visit": "visitMonth", "likes": "like"}[*sort]
	if !ok {
		return nil, fmt.Errorf("invalid --sort %q", *sort)
	}
	if *use != "" && !oneOf(*use, "dinner", "lunch", "takeout", "delivery", "other") {
		return nil, fmt.Errorf("invalid --use %q", *use)
	}
	if *page < 1 {
		return nil, errors.New("--page must be at least 1")
	}
	id, err := oneID(fs.Args())
	if err != nil {
		return nil, err
	}
	values := url.Values{"restaurant_id": {id}, "page": {strconv.Itoa(*page)}, "sort_mode": {sortValue}}
	if *use != "" {
		values.Set("use_type", *use)
	}
	if *keyword != "" {
		values.Set("free_keyword", *keyword)
	}
	return client.Get(ctx, "restaurant_detail/review_list", values)
}

func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func budgetValue(n int) (string, error) {
	for _, allowed := range []int{1000, 2000, 3000, 4000, 5000, 6000, 8000, 10000, 15000, 20000, 30000, 40000, 50000, 60000, 80000, 100000} {
		if n == allowed {
			return "yen" + strconv.Itoa(n), nil
		}
	}
	return "", errors.New("unsupported amount (use 1000, 2000, 3000, 4000, 5000, 6000, 8000, 10000, 15000, 20000, 30000, 40000, 50000, 60000, 80000, or 100000)")
}

var restaurantID = regexp.MustCompile(`(?:^|/)([0-9]{6,10})(?:/|$)`)

func oneID(args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("exactly one restaurant ID or Tabelog URL is required")
	}
	if _, err := strconv.ParseUint(args[0], 10, 64); err == nil {
		return args[0], nil
	}
	m := restaurantID.FindStringSubmatch(args[0])
	if len(m) != 2 {
		return "", fmt.Errorf("cannot find a restaurant ID in %q", args[0])
	}
	return m[1], nil
}

func oneOf(s string, values ...string) bool {
	for _, value := range values {
		if s == value {
			return true
		}
	}
	return false
}

func flagsSet(fs *flag.FlagSet, names ...string) []bool {
	seen := make(map[string]bool, len(names))
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	set := make([]bool, len(names))
	for i, name := range names {
		set[i] = seen[name]
	}
	return set
}

func writeJSON(w io.Writer, raw json.RawMessage) error {
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

func usage(w io.Writer) {
	fmt.Fprintln(w, `tblg queries the Japanese Tabelog app and writes JSON to stdout.

Usage:
  tblg search [flags] <query>
  tblg store <restaurant-id-or-url>
  tblg items [--type TYPE] <restaurant-id-or-url>
  tblg images [flags] <restaurant-id-or-url>
  tblg reviews [flags] <restaurant-id-or-url>
  tblg version

Run "tblg <command> -h" for command flags. Japanese text is returned as-is; tblg does not translate.`)
}
