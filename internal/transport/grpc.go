package transport

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/cv70/knowkeep/internal/domain"
	"github.com/cv70/knowkeep/internal/service"
	pb "github.com/cv70/knowkeep/gen/go/knowkeep/storage/v1" // protobuf-generated
)

// GRPCServer wraps the gRPC service implementations.
type GRPCServer struct {
	pb.UnimplementedKnowledgeAtomServiceServer
	atomSvc   *service.AtomService
	ingestSvc *service.IngestionService
	logger    zerolog.Logger
}

func NewGRPCServer(atomSvc *service.AtomService, ingestSvc *service.IngestionService) *GRPCServer {
	return &GRPCServer{
		atomSvc:   atomSvc,
		ingestSvc: ingestSvc,
		logger:    zerolog.New(zerolog.ConsoleWriter{Out: log.Writer()}).With().Timestamp().Logger(),
	}
}

func (s *GRPCServer) CreateAtom(ctx context.Context, req *pb.CreateAtomRequest) (*pb.CreateAtomResponse, error) {
	tenantID, userID := mustParseUUID(req.TenantId), mustParseUUID(req.UserId)

	atom, _, err := s.ingestSvc.Ingest(ctx, &domain.CreateAtomInput{
		TenantID:          tenantID,
		UserID:            userID,
		AtomType:          domain.AtomType(req.AtomType.String()),
		Title:             req.Title,
		ContentMarkdown:   req.ContentMarkdown,
		ContentPlaintext:  req.ContentPlaintext,
		LanguageCode:      req.LanguageCode,
		SourceConnectorID: req.SourceConnectorId,
		SourceURI:         req.SourceUri,
	})
	if err != nil {
		return nil, fmt.Errorf("create atom: %w", err)
	}

	return &pb.CreateAtomResponse{Atom: domainAtomToProto(atom)}, nil
}

func (s *GRPCServer) GetAtom(ctx context.Context, req *pb.GetAtomRequest) (*pb.GetAtomResponse, error) {
	tenantID := mustParseUUID(req.TenantId)
	atomID := mustParseUUID(req.AtomId)

	atom, err := s.atomSvc.Get(ctx, tenantID, atomID)
	if err != nil {
		return nil, fmt.Errorf("get atom: %w", err)
	}

	return &pb.GetAtomResponse{Atom: domainAtomToProto(atom)}, nil
}

func (s *GRPCServer) ListAtoms(ctx context.Context, req *pb.ListAtomsRequest) (*pb.ListAtomsResponse, error) {
	tenantID := mustParseUUID(req.TenantId)

	filter := domain.AtomFilter{
		TenantID: tenantID,
		Limit:    int(req.PageSize),
	}
	if req.PageSize == 0 {
		filter.Limit = 50
	}

	atoms, total, err := s.atomSvc.List(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("list atoms: %w", err)
	}

	protoAtoms := make([]*pb.KnowledgeAtom, len(atoms))
	for i, a := range atoms {
		protoAtoms[i] = domainAtomToProto(a)
	}

	return &pb.ListAtomsResponse{
		Atoms:      protoAtoms,
		TotalCount: int32(total),
	}, nil
}

func (s *GRPCServer) DeleteAtom(ctx context.Context, req *pb.DeleteAtomRequest) (*pb.DeleteAtomResponse, error) {
	tenantID := mustParseUUID(req.TenantId)
	atomID := mustParseUUID(req.AtomId)

	if err := s.atomSvc.Delete(ctx, tenantID, atomID, req.HardDelete); err != nil {
		return nil, fmt.Errorf("delete atom: %w", err)
	}

	return &pb.DeleteAtomResponse{Success: true}, nil
}

// Run starts the gRPC server on the given port.
func (s *GRPCServer) Run(port int) error {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("gRPC listen: %w", err)
	}

	grpcServer := grpc.NewServer()
	pb.RegisterKnowledgeAtomServiceServer(grpcServer, s)
	reflection.Register(grpcServer)

	s.logger.Info().Int("port", port).Msg("gRPC server starting")
	return grpcServer.Serve(lis)
}

// --- Proto conversion helpers ---

func domainAtomToProto(atom *domain.KnowledgeAtom) *pb.KnowledgeAtom {
	return &pb.KnowledgeAtom{
		AtomId:            atom.ID.String(),
		TenantId:          atom.TenantID.String(),
		UserId:            atom.UserID.String(),
		AtomType:          pb.AtomType(pb.AtomType_value[string(atom.AtomType)]),
		State:             pb.AtomState(pb.AtomState_value[string(atom.State)]),
		Title:             atom.Title,
		ContentMarkdown:   atom.ContentMarkdown,
		ContentPlaintext:  atom.ContentPlaintext,
		LanguageCode:      atom.LanguageCode,
		SourceConnectorId: atom.SourceConnectorID,
		SourceUri:         atom.SourceURI,
		SourceFingerprint: atom.SourceFingerprint,
		OccurredAt:        timestamppb.New(atom.OccurredAt),
		IngestedAt:        timestamppb.New(atom.IngestedAt),
		UpdatedAt:         timestamppb.New(atom.UpdatedAt),
		Version:           atom.Version,
	}
}

func mustParseUUID(s string) [16]byte {
	uid, err := parseUUID(s)
	if err != nil {
		// In gRPC, we return the zero UUID; validation should happen before
		return [16]byte{}
	}
	return uid
}

func parseUUID(s string) ([16]byte, error) {
	if len(s) == 0 {
		return [16]byte{}, nil
	}
	u, err := uuid.Parse(s)
	if err != nil {
		return [16]byte{}, err
	}
	return u, nil
}