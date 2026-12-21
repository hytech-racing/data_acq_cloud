package subscribers

import (
	"fmt"
	"io"
	"math"

	"go-hep.org/x/hep/hplot"
	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotutil"
	"gonum.org/v1/plot/vg"
)

// PositionTracker dead-reckons a planar position from body-frame velocity and angular rates.
type PositionTracker struct {
	lastLogTime uint64
	started     bool
	orientation [3][3]float64
	x, y        float64
}

func NewPositionTracker() *PositionTracker {
	return &PositionTracker{
		orientation: [3][3]float64{
			{1, 0, 0},
			{0, 1, 0},
			{0, 0, 1},
		},
	}
}

func (t *PositionTracker) AddSample(logTime uint64, velXKmh, velYKmh, rateXDegS, rateYDegS, rateZDegS float64) (float64, float64) {
	if !t.started {
		t.started = true
		t.lastLogTime = logTime
		return 0, 0
	}

	if logTime <= t.lastLogTime {
		return t.x, t.y
	}

	dt := float64(logTime-t.lastLogTime) / 1e9
	t.lastLogTime = logTime

	degToRad := math.Pi / 180
	omega := [3]float64{rateXDegS * degToRad, rateYDegS * degToRad, rateZDegS * degToRad}
	t.orientation = mul3(t.orientation, rotationFromAngularVelocity(omega, dt))

	vx := velXKmh / 3.6
	vy := velYKmh / 3.6

	wx := t.orientation[0][0]*vx + t.orientation[0][1]*vy
	wy := t.orientation[1][0]*vx + t.orientation[1][1]*vy

	t.x += wx * dt
	t.y += wy * dt

	return t.x, t.y
}

func mul3(a, b [3][3]float64) [3][3]float64 {
	var out [3][3]float64
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func skew(w [3]float64) [3][3]float64 {
	return [3][3]float64{
		{0, -w[2], w[1]},
		{w[2], 0, -w[0]},
		{-w[1], w[0], 0},
	}
}

func rotationFromAngularVelocity(omega [3]float64, dt float64) [3][3]float64 {
	phi := [3]float64{omega[0] * dt, omega[1] * dt, omega[2] * dt}
	theta := math.Sqrt(phi[0]*phi[0] + phi[1]*phi[1] + phi[2]*phi[2])

	if theta < 1e-12 {
		k := skew(phi)
		return [3][3]float64{
			{1, k[0][1], k[0][2]},
			{k[1][0], 1, k[1][2]},
			{k[2][0], k[2][1], 1},
		}
	}

	k := skew([3]float64{phi[0] / theta, phi[1] / theta, phi[2] / theta})
	k2 := mul3(k, k)
	sinTheta := math.Sin(theta)
	oneMinusCos := 1 - math.Cos(theta)

	var r [3][3]float64
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			identity := 0.0
			if i == j {
				identity = 1.0
			}
			r[i][j] = identity + sinTheta*k[i][j] + oneMinusCos*k2[i][j]
		}
	}
	return r
}

// GenerateGonumPlot takes in x and y coordinates as well as the bounds of the plot
// in the form of mins and maxs of the X and Y components.
// If successful, it returns a writer to the Gonum plot
func GenerateGonumPlot(xs, ys *[]float64, minX, maxX, minY, maxY float64) (*io.WriterTo, error) {
	p := plot.New()
	p.Title.Text = "OMS Position Data"
	p.X.Label.Text = "x (m)"
	p.Y.Label.Text = "y (m)"
	p.HideAxes()

	minValue := math.Min(minX, minY)
	maxValue := math.Max(maxX, maxY)
	padding := 1.0
	if span := maxValue - minValue; span != 0 {
		padding = 0.05 * span
	}
	p.X.Min = minValue - padding
	p.X.Max = maxValue + padding
	p.Y.Min = minValue - padding
	p.Y.Max = maxValue + padding

	err := plotutil.AddScatters(p, "OMS Position Data", hplot.ZipXY(*xs, *ys))
	if err != nil {
		return nil, fmt.Errorf("could not create scatters: %+v", err)
	}

	writer, err := p.WriterTo(25*vg.Centimeter, 25*vg.Centimeter, "png")
	if err != nil {
		return nil, fmt.Errorf("could not get plot writer: %+v", err)
	}

	return &writer, nil
}
