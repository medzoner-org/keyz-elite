//go:build linux || darwin

package hidraw

// vendorCollection is the settings collection of the report descriptor: usage 0xff02/2,
// with a Feature report 9 of 520 bytes, its number included.
const vendorCollection = "\x06\x02\xff\x09\x02\xa1\x01\x85\x09\x15\x00\x26\xff\x00\x75\x08" +
	"\x95\x07\x09\x02\x81\x00\x15\x00\x26\xff\x00\x19\x01\x29\x02" +
	"\x75\x08\x96\x07\x02\xb1\x02\xc0"
