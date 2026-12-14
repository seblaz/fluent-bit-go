package main

/*
#include <stdlib.h>
*/
import "C"
import (
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"github.com/fluent/fluent-bit-go/input"
)

// cmetrics msgpack schema constants (see cmetrics' cmt_encode_msgpack.h and cmetrics.h).
// They must be encoded as unsigned integers, so they are typed as uint64.
const (
	cmtMsgpackVersion uint64 = 2
	cmtCounter        uint64 = 0
	cmtGauge          uint64 = 1
)

var collections float64

//export FLBPluginRegister
func FLBPluginRegister(def unsafe.Pointer) int {
	return input.FLBPluginRegisterWithOptions(def,
		input.WithName("gmetrics"),
		input.WithDescription("metrics GO!"),
		input.WithEventType(input.FLB_INPUT_METRICS))
}

//export FLBPluginInit
func FLBPluginInit(plugin unsafe.Pointer) int {
	return input.FLB_OK
}

// The cmetrics msgpack decoder reads some keys only after others (for example, a
// metric family's "values" need its "meta"), so the payload is built from structs,
// which keep the key order of cmetrics' own encoder, instead of maps, whose order
// is random.
type (
	cmtContext struct {
		Meta    cmtContextMeta `codec:"meta"`
		Metrics []cmtMetric    `codec:"metrics"`
	}

	cmtContextMeta struct {
		Cmetrics   map[string]interface{} `codec:"cmetrics"`
		External   map[string]interface{} `codec:"external"`
		Processing cmtProcessing          `codec:"processing"`
	}

	cmtProcessing struct {
		StaticLabels []interface{} `codec:"static_labels"`
	}

	cmtMetric struct {
		Meta   cmtMetricMeta `codec:"meta"`
		Values []cmtSample   `codec:"values"`
	}

	cmtMetricMeta struct {
		Ver    uint64   `codec:"ver"`
		Type   uint64   `codec:"type"`
		Opts   cmtOpts  `codec:"opts"`
		Labels []string `codec:"labels"`
	}

	cmtOpts struct {
		Ns   string `codec:"ns"`
		Ss   string `codec:"ss"`
		Name string `codec:"name"`
		Desc string `codec:"desc"`
	}

	cmtSample struct {
		Ts     uint64   `codec:"ts"`
		Value  float64  `codec:"value"`
		Labels []string `codec:"labels"`
	}
)

// metric builds one cmetrics metric family: its metadata plus its samples.
// labelKeys are the label names shared by every sample of the family.
func metric(metricType uint64, name, desc string, labelKeys []string, samples ...cmtSample) cmtMetric {
	return cmtMetric{
		Meta: cmtMetricMeta{
			Ver:  cmtMsgpackVersion,
			Type: metricType,
			Opts: cmtOpts{
				Ns:   "go",
				Ss:   "gmetrics",
				Name: name,
				Desc: desc,
			},
			Labels: labelKeys,
		},
		Values: samples,
	}
}

// sample builds a single data point. The timestamp is in nanoseconds and must be
// an unsigned integer; the value must be a float64. labelValues follow the order
// of the family labelKeys.
func sample(ts uint64, value float64, labelValues ...string) cmtSample {
	if labelValues == nil {
		// A nil slice is encoded as msgpack nil, but cmetrics expects an array.
		labelValues = []string{}
	}
	return cmtSample{
		Ts:     ts,
		Value:  value,
		Labels: labelValues,
	}
}

//export FLBPluginInputCallback
func FLBPluginInputCallback(data *unsafe.Pointer, size *C.size_t) int {
	ts := uint64(time.Now().UnixNano())
	collections++

	// A cmetrics context: {"meta": {...}, "metrics": [...]}.
	context := cmtContext{
		Meta: cmtContextMeta{
			Cmetrics:   map[string]interface{}{},
			External:   map[string]interface{}{},
			Processing: cmtProcessing{StaticLabels: []interface{}{}},
		},
		Metrics: []cmtMetric{
			metric(cmtCounter, "collections_total", "Number of collections.", []string{"plugin"},
				sample(ts, collections, "gmetrics")),
			metric(cmtGauge, "goroutines", "Number of goroutines.", []string{},
				sample(ts, float64(runtime.NumGoroutine()))),
		},
	}

	enc := input.NewEncoder()
	packed, err := enc.Encode(context)
	if err != nil {
		fmt.Println("Can't convert to msgpack:", context, err)
		return input.FLB_ERROR
	}

	length := len(packed)
	*data = C.CBytes(packed)
	*size = C.size_t(length)
	// For emitting interval adjustment.
	time.Sleep(1000 * time.Millisecond)

	return input.FLB_OK
}

//export FLBPluginInputCleanupCallback
func FLBPluginInputCleanupCallback(data unsafe.Pointer) int {
	return input.FLB_OK
}

//export FLBPluginExit
func FLBPluginExit() int {
	return input.FLB_OK
}

func main() {
}
