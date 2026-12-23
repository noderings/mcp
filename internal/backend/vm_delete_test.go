package backend

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	protov1 "github.com/noderings/mcp/gen/proto/v1"
	"github.com/noderings/mcp/internal/mcp/toolerr"
)

const testVMID = "11111111-1111-1111-1111-111111111111"

type stubVMs struct {
	protov1.VirtualMachineServiceClient
	gotID string
	resp  *protov1.SuccessResponse
	err   error
}

func (s *stubVMs) DeleteVirtualMachine(_ context.Context, in *protov1.DeleteVirtualMachineRequest, _ ...grpc.CallOption) (*protov1.SuccessResponse, error) {
	s.gotID = in.GetId()
	if s.err != nil {
		return nil, s.err
	}
	return s.resp, nil
}

func TestGRPCDeleteVirtualMachine(t *testing.T) {
	t.Run("sends_id_and_maps_success", func(t *testing.T) {
		stub := &stubVMs{resp: &protov1.SuccessResponse{Success: true}}
		c := &grpcClient{timeout: time.Second, vms: stub}

		got, err := c.DeleteVirtualMachine(context.Background(), testVMID)
		require.NoError(t, err)
		require.Equal(t, &WriteResult{Success: true}, got)
		require.Equal(t, testVMID, stub.gotID)
	})

	t.Run("nil_response_is_not_found", func(t *testing.T) {
		c := &grpcClient{timeout: time.Second, vms: &stubVMs{}}

		_, err := c.DeleteVirtualMachine(context.Background(), testVMID)
		require.Error(t, err)
		require.Equal(t, toolerr.CodeNotFound, toolerr.Map(err).Code)
	})

	t.Run("backend_error_is_returned_unchanged", func(t *testing.T) {
		want := status.Error(codes.NotFound, "Virtual machine not found or not active.")
		c := &grpcClient{timeout: time.Second, vms: &stubVMs{err: want}}

		_, err := c.DeleteVirtualMachine(context.Background(), testVMID)
		require.ErrorIs(t, err, want)
	})
}

func TestHTTPDeleteVirtualMachine(t *testing.T) {
	c := newCatalogHTTPClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "/v1/virtual-machines/"+testVMID, r.URL.Path)
		require.Equal(t, "Bearer sa-jwt", r.Header.Get("Authorization"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Empty(t, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"success":true}`)
	})

	got, err := c.DeleteVirtualMachine(context.Background(), testVMID)
	require.NoError(t, err)
	require.Equal(t, &WriteResult{Success: true}, got)
}
