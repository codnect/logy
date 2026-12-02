// Copyright 2025 Codnect
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package glog

import (
	"context"
	"encoding/json"
	"os"
	"strings"
)

const (
	DefaultSyslogFormat   = "%d %p %s%e%n"
	DefaultSyslogEndpoint = "localhost:514"
)

type Facility int

const (
	FacilityKernel Facility = iota + 1
	FacilityUserLevel
	FacilityMailSystem
	FacilitySystemDaemons
	FacilitySecurity
	FacilitySyslogd
	FacilityLinePrinter
	FacilityNetworkNews
	FacilityUUCP
	FacilityClockDaemon
	FacilitySecurity2
	FacilityFTPDaemon
	FacilityNTP
	FacilityLogAudit
	FacilityLogAlert
	FacilityClockDaemon2
	FacilityLocalUse0
	FacilityLocalUse1
	FacilityLocalUse2
	FacilityLocalUse3
	FacilityLocalUse4
	FacilityLocalUse5
	FacilityLocalUse6
	FacilityLocalUse7
)

var (
	facilityValues = map[string]Facility{
		"kernel":         FacilityKernel,
		"user-level":     FacilityUserLevel,
		"mail-system":    FacilityMailSystem,
		"system-daemons": FacilitySystemDaemons,
		"security":       FacilitySecurity,
		"syslogd":        FacilitySyslogd,
		"line-printer":   FacilityLinePrinter,
		"network-news":   FacilityNetworkNews,
		"uucp":           FacilityUUCP,
		"clock-daemon":   FacilityClockDaemon,
		"security2":      FacilitySecurity2,
		"ftp-daemon":     FacilityFTPDaemon,
		"ntp":            FacilityNTP,
		"log-audit":      FacilityLogAudit,
		"log-alert":      FacilityLogAlert,
		"local-use-0":    FacilityLocalUse0,
		"local-use-1":    FacilityLocalUse1,
		"local-use-2":    FacilityLocalUse2,
		"local-use-3":    FacilityLocalUse3,
		"local-use-4":    FacilityLocalUse4,
		"local-use-5":    FacilityLocalUse5,
		"local-use-6":    FacilityLocalUse6,
		"local-use-7":    FacilityLocalUse7,
	}
)

func (f *Facility) String() string {
	for str, val := range facilityValues {
		if val == *f {
			return str
		}
	}

	return ""
}

func (f *Facility) MarshalJSON() ([]byte, error) {
	var builder strings.Builder
	builder.WriteByte('"')
	builder.WriteString(f.String())
	builder.WriteByte('"')
	return []byte(builder.String()), nil
}

func (f Facility) MarshalYAML() (interface{}, error) {
	return f.String(), nil
}

type SysLogType int

const (
	RFC5424 SysLogType = iota + 1
	RFC3164
)

var (
	syslogTypes = map[string]SysLogType{
		"rfc3164": RFC3164,
		"rfc5424": RFC5424,
	}
)

func (t *SysLogType) String() string {
	switch *t {
	case RFC3164:
		return "rfc3164"
	case RFC5424:
		return "rfc5424"
	default:
		return ""
	}
}

type Protocol string

const (
	ProtocolTCP Protocol = "tcp"
	ProtocolUDP Protocol = "udp"
)

func (p *Protocol) String() string {
	return string(*p)
}

func (p *Protocol) MarshalJSON() ([]byte, error) {
	var builder strings.Builder
	builder.WriteByte('"')
	builder.WriteString(p.String())
	builder.WriteByte('"')
	return []byte(builder.String()), nil
}

func (p Protocol) MarshalYAML() (interface{}, error) {
	return p.String(), nil
}

func (p *Protocol) UnmarshalJSON(data []byte) error {
	var protocol string
	if err := json.Unmarshal(data, &protocol); err != nil {
		return err
	}

	switch strings.ToLower(protocol) {
	case "udp":
		*p = ProtocolUDP
	default:
		*p = ProtocolTCP
	}

	return nil
}

type SyslogOptions struct {
	Enabled  bool       `json:"enabled" yaml:"enabled"`
	Endpoint string     `json:"endpoint" yaml:"endpoint"`
	AppName  string     `json:"app-name" yaml:"app-name"`
	Hostname string     `json:"hostname" yaml:"hostname"`
	Facility Facility   `json:"facility" yaml:"facility"`
	LogType  SysLogType `json:"log-type" yaml:"log-type"`
	Protocol Protocol   `json:"protocol" yaml:"protocol"`
	Format   string     `json:"format" yaml:"format"`
	Level    Level      `json:"level" yaml:"level"`
}

func DefaultSyslogOptions() SyslogOptions {
	return SyslogOptions{
		Enabled:  false,
		Endpoint: DefaultSyslogEndpoint,
		AppName:  os.Args[0],
		Hostname: "",
		Facility: FacilityUserLevel,
		LogType:  RFC5424,
		Protocol: ProtocolTCP,
		Format:   "rfc5424",
		Level:    LevelInfo,
	}
}

type SyslogHandler struct {
	opts SyslogOptions
}

func NewSyslogHandler(opts SyslogOptions) *SyslogHandler {
	return &SyslogHandler{
		opts: opts,
	}
}

func (c *SyslogHandler) Configure(opts SyslogOptions) error {
	return nil
}

func (s *SyslogHandler) IsLoggable(record Record) bool {
	return false
}

func (s *SyslogHandler) Handle(ctx context.Context, record Record) error {
	return nil
}
