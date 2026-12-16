package radius

import (
	"testing"

	"github.com/carlosrabelo/ispman/ispman/internal/domain"
)

func TestBuildSyncPlan(t *testing.T) {
	plan512 := &domain.Plan{
		Code:        "OFDM-0101",
		RadiusGroup: "PPPOE-512K",
		SyncRadius:  true,
	}
	planMail := &domain.Plan{
		Code:        "MAIL-0001",
		RadiusGroup: "PPP",
		SyncRadius:  false,
	}

	tests := []struct {
		name       string
		sub        domain.Subscriber
		plan       *domain.Plan
		wantActive bool
		wantGroup  string
		wantIP     string
	}{
		{
			name: "active with static ip and plan",
			sub: domain.Subscriber{
				RadiusUsername: "nn.joao",
				PasswordPlain:  "abc12345",
				StaticIP:       "10.99.0.10",
				Status:         domain.StatusActive,
			},
			plan:       plan512,
			wantActive: true,
			wantGroup:  "PPPOE-512K",
			wantIP:     "10.99.0.10",
		},
		{
			name: "active without plan falls back to PPP",
			sub: domain.Subscriber{
				RadiusUsername: "joao",
				PasswordPlain:  "abc12345",
				Status:         domain.StatusActive,
			},
			plan:       nil,
			wantActive: true,
			wantGroup:  "PPP",
		},
		{
			name: "blocked subscriber produces inactive spec",
			sub: domain.Subscriber{
				RadiusUsername: "nn.joao",
				PasswordPlain:  "abc12345",
				StaticIP:       "10.99.0.10",
				Status:         domain.StatusBlocked,
			},
			plan:       plan512,
			wantActive: false,
		},
		{
			name: "canceled subscriber produces inactive spec",
			sub: domain.Subscriber{
				RadiusUsername: "nn.joao",
				PasswordPlain:  "abc12345",
				Status:         domain.StatusCanceled,
			},
			plan:       plan512,
			wantActive: false,
		},
		{
			name: "non-radius plan (mail/suspended) produces inactive spec",
			sub: domain.Subscriber{
				RadiusUsername: "joao",
				PasswordPlain:  "abc12345",
				Status:         domain.StatusActive,
			},
			plan:       planMail,
			wantActive: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := BuildSyncPlan(tt.sub, tt.plan)
			if spec.Active != tt.wantActive {
				t.Fatalf("Active = %v, want %v", spec.Active, tt.wantActive)
			}
			if !tt.wantActive {
				if spec.Check != nil || len(spec.Reply) != 0 || spec.Group != "" {
					t.Fatalf("expected empty sync spec for inactive subscriber, got %+v", spec)
				}
				return
			}
			if spec.Check == nil || spec.Check.Attribute != "Cleartext-Password" || spec.Check.Op != ":=" || spec.Check.Value != tt.sub.PasswordPlain {
				t.Fatalf("unexpected radcheck spec: %+v", spec.Check)
			}
			if spec.Group != tt.wantGroup {
				t.Fatalf("Group = %q, want %q", spec.Group, tt.wantGroup)
			}
			if tt.wantIP != "" {
				if len(spec.Reply) != 1 || spec.Reply[0].Attribute != "Framed-IP-Address" || spec.Reply[0].Value != tt.wantIP {
					t.Fatalf("unexpected radreply spec: %+v", spec.Reply)
				}
			} else if len(spec.Reply) != 0 {
				t.Fatalf("expected no radreply entries, got %+v", spec.Reply)
			}
		})
	}
}
