package s3

import "io"

type S3Object interface {
	sealed()
}

type ReadableS3Object struct {
	Reader io.Reader
}

func (ReadableS3Object) sealed() {}

type WriteableS3Object struct {
	Writer io.WriterTo
}

func (WriteableS3Object) sealed() {}
