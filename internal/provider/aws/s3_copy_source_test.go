package aws

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// Both copy tools confirm with HeadBucket that the source bucket lies in a region the connection allows, and send
// no copy otherwise.
func TestS3CopySourceRegion(t *testing.T) {
	const result = `<CopyObjectResult ` + s3NS + `><ETag>"abc"</ETag></CopyObjectResult>`
	tools := []struct{ id, args, result string }{
		{"aws.s3.object.copy", `{"bucket":"my-bucket","key":"k","copy_source":"/source-bucket/k?versionId=v1"}`, result},
		{mpCopy, `{"bucket":"my-bucket","key":"k","upload_id":"UP1","part_number":1,"copy_source":"source-bucket/k",` +
			`"copy_source_range":"bytes=0-9"}`, strings.ReplaceAll(result, "CopyObjectResult", "CopyPartResult")},
	}
	sources := []struct {
		name  string
		head  reply
		sends int
	}{
		{"allowed region", reply{status: 200, header: map[string]string{"X-Amz-Bucket-Region": testRegion}}, 1},
		{"reports a foreign region", reply{status: 200, header: map[string]string{"X-Amz-Bucket-Region": "ap-south-1"}}, 0},
		{"redirects", reply{status: 301, header: map[string]string{"X-Amz-Bucket-Region": "ap-south-1"}}, 0},
		{"refused", reply{status: 403}, 0},
	}
	for _, tool := range tools {
		for _, source := range sources {
			t.Run(tool.id+"/"+source.name, func(t *testing.T) {
				f := direct(func(r sent, _ int) reply {
					if r.method == "HEAD" {
						return source.head
					}
					return xmlReply(tool.result)
				})
				e := newConnEnv(t, f, baseValues(), config.Connection{Tools: []string{tool.id},
					Targets: []string{"account/" + testAccount, "region/" + testRegion}})
				_, err := e.invokeConfirmed(tool.id, tool.args, true)
				heads, copies := 0, 0
				for _, r := range restRequests(f) {
					if r.method == "HEAD" {
						heads++
					} else {
						copies++
					}
				}
				if heads != 1 || copies != source.sends || (err == nil) != (source.sends == 1) {
					t.Fatalf("heads = %d, copies = %d, err = %v", heads, copies, err)
				}
				for _, hidden := range []string{"source-bucket", "ap-south-1", testRegion} {
					if err != nil && strings.Contains(err.Error(), hidden) {
						t.Errorf("the refusal names %q: %v", hidden, err)
					}
				}
			})
		}
	}
}
