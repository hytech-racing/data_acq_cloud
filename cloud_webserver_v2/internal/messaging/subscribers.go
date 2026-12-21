package messaging

import (
	"fmt"
	"log"
	"math"
	"reflect"

	"github.com/jhump/protoreflect/dynamic"

	"github.com/hytech-racing/cloud-webserver-v2/internal/utils"

	"github.com/hytech-racing/cloud-webserver-v2/internal/messaging/subscribers"
)

/*
This is where all the subscribers live.
NOTE: NOT ALL OF THESE ARE RAN AT THE SAME TIME.
Any publisher can send messages to any combination of these subscribers.
Lots of the internal logic for the subscribers lives in the messaging/subscribers directory.
*/

const (
	EOF  = "EOF_MESSAGE"
	INIT = "INIT_MESSAGE"
)

const (
	LATLON = "vn_plot"
	HDF5   = "matlab_writer"
)

// Subscriber function type serves as a common header for all subscribers to a publisher
type SubscriberFunc func(id int, subscriberName string, ch <-chan SubscribedMessage, results chan<- SubscriberResult)

func PrintMessages(id int, subscriberName string, ch <-chan SubscribedMessage, results chan<- SubscriberResult) {
	mx_accel := 0.0
	mx_y_accel := 0.0
	for msg := range ch {
		println(msg.content.Data)
	}

	result := make(map[string]interface{})
	result["out"] = "Done printing"

	fmt.Println(mx_accel)
	fmt.Println(mx_y_accel)
	if results != nil {
		results <- SubscriberResult{SubscriberID: id, SubscriberName: subscriberName, ResultData: result}
	}
}

func float32Field(msg *dynamic.Message, fieldName string) (float32, bool) {
	fieldDescriptor := msg.FindFieldDescriptorByName(fieldName)
	if fieldDescriptor == nil {
		return 0, false
	}

	value := msg.GetField(fieldDescriptor)
	if value == nil {
		return 0, false
	}

	f, ok := value.(float32)
	if !ok {
		log.Printf("%s is not a float32, it is a: %v", fieldName, reflect.TypeOf(value))
		return 0, false
	}

	return f, true
}

func PlotLatLon(id int, subscriberName string, ch <-chan SubscribedMessage, results chan<- SubscriberResult) {
	xs := make([]float64, 0)
	ys := make([]float64, 0)
	minX, maxX, minY, maxY := math.MaxFloat64, -math.MaxFloat64, math.MaxFloat64, -math.MaxFloat64
	tracker := subscribers.NewPositionTracker()

	for msg := range ch {
		if msg.GetContent().Topic == EOF {
			break
		}

		data := msg.GetContent().Data

		motionPoi, ok := data["motion_poi"].(*dynamic.Message)
		if !ok || motionPoi == nil {
			continue
		}
		rateDegS, ok := data["rate_deg_s"].(*dynamic.Message)
		if !ok || rateDegS == nil {
			continue
		}

		velX, ok := float32Field(motionPoi, "vel_x_kmh")
		if !ok {
			continue
		}
		velY, ok := float32Field(motionPoi, "vel_y_kmh")
		if !ok {
			continue
		}
		rateX, ok := float32Field(rateDegS, "x")
		if !ok {
			continue
		}
		rateY, ok := float32Field(rateDegS, "y")
		if !ok {
			continue
		}
		rateZ, ok := float32Field(rateDegS, "z")
		if !ok {
			continue
		}

		x, y := tracker.AddSample(
			msg.GetContent().LogTime,
			float64(velX), float64(velY),
			float64(rateX), float64(rateY), float64(rateZ),
		)

		minX = math.Min(minX, x)
		maxX = math.Max(maxX, x)
		minY = math.Min(minY, y)
		maxY = math.Max(maxY, y)

		xs = append(xs, x)
		ys = append(ys, y)
	}

	if len(xs) == 0 {
		log.Printf("no OMS position points were found for subscriber %s", subscriberName)
		return
	}

	writerTo, err := subscribers.GenerateGonumPlot(&xs, &ys, minX, maxX, minY, maxY)
	if err != nil {
		log.Println(err)
		return
	}

	result := make(map[string]interface{})
	result["writer_to"] = writerTo

	if results != nil {
		results <- SubscriberResult{SubscriberID: id, SubscriberName: subscriberName, ResultData: result}
	}
}

func CreateRawHDF5File(id int, subscriberName string, ch <-chan SubscribedMessage, results chan<- SubscriberResult) {
	var hdf5Writer *subscribers.RawHDF5Writer
	var fileName string
	var filePath string
	for msg := range ch {
		if msg.GetContent().Topic == EOF {
			break
		} else if msg.GetContent().Topic == INIT {
			if name, exists := msg.GetContent().Data["file_name"]; exists {
				fileName = name.(string)
			} else {
				log.Printf("no file name was provided for the hdf5 file")
				return
			}

			if path, exists := msg.GetContent().Data["file_path"]; exists {
				filePath = path.(string)
			} else {
				log.Printf("No HDF5 file was generated for %v: no file path was provided for the hdf5 file", fileName)
				return
			}
			var err error
			hdf5Writer, err = subscribers.CreateRawHDF5Writer(filePath, fileName)
			if err != nil {
				log.Printf("No HDF5 file was generated for %v: could not start matlab worker: %v", fileName, err)
				return
			}
		} else if hdf5Writer != nil {
			if err := hdf5Writer.AddSignalValue(msg.GetContent()); err != nil {
				log.Printf("could not add signal value to hdf5 file: %v", err)
			}
		}
	}

	if hdf5Writer.MaxSignalLength() > 0 {
		err := hdf5Writer.HDF5Writer.ChunkWrite(hdf5Writer.AllSignalData())
		if err != nil {
			log.Printf("could not chunk write hdf5 file: %v", err)
		}
	}

	err := hdf5Writer.HDF5Writer.Close()
	if err != nil {
		log.Printf("could not close hdf5 file: %v", err)
	}

	result := make(map[string]interface{})
	result["file_path"] = hdf5Writer.FilePath()
	if results != nil {
		results <- SubscriberResult{SubscriberID: id, SubscriberName: subscriberName, ResultData: result}
	}
}

func getInterpolatedSchemaMap(message *SubscribedMessage) (map[string]map[string][]float64, error) {
	data := message.GetContent().Data

	if schemas, found := data["schema_list"]; found {
		if reflect.TypeOf(schemas) != reflect.SliceOf(reflect.TypeOf("")) {
			return nil, fmt.Errorf("correct schema is not provided for matlab generation")
		}

		return utils.GetMcapSchemaMap(schemas.([]string))
	}

	return nil, fmt.Errorf("correct schema is not provided for matlab generation")
}
