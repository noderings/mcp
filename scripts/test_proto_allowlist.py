"""Tests for scripts/proto-allowlist.py. Run: python3 -m unittest discover -s scripts -p 'test_*.py'"""

from __future__ import annotations

import importlib.util
import io
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

SCRIPT = Path(__file__).with_name("proto-allowlist.py")
spec = importlib.util.spec_from_file_location("proto_allowlist", SCRIPT)
reducer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(reducer)

SERVICES = """syntax = "proto3";

package proto.v1;

import "google/api/annotations.proto";
import "google/protobuf/empty.proto";
import "proto/v1/msgs.proto";
import "proto/v1/unused.proto";

// Internal note that must not be published.
service ThingService {
  // Kept.
  rpc GetThing(GetThingRequest) returns (Thing) {
    option (google.api.http) = {get: "/v1/things/{id}"};
  }
  /* Dropped: not allow-listed. */
  rpc DeleteThing(DeleteThingRequest) returns (google.protobuf.Empty) {
    option (google.api.http) = {delete: "/v1/things/{id}"};
  }
}

service AdminService {
  rpc Ban(BanRequest) returns (google.protobuf.Empty);
}
"""

MSGS = """syntax = "proto3";

package proto.v1;

message GetThingRequest {
  string id = 1; // the id
}

message Thing {
  string id = 1;
  Part part = 2;
  Kind kind = 3;
}

message Part {
  string name = 1;
}

enum Kind {
  KIND_UNSPECIFIED = 0;
}

message DeleteThingRequest {
  string id = 1;
}

message BanRequest {
  string reason = 1;
}

message KeptByType {
  string note = 1;
}
"""

UNUSED = """syntax = "proto3";

package proto.v1;

message Orphan {
  string x = 1;
}
"""


class ReducerTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.protos = self.root / "proto"
        self.protos.mkdir()
        (self.protos / "services.proto").write_text(SERVICES)
        (self.protos / "msgs.proto").write_text(MSGS)
        (self.protos / "unused.proto").write_text(UNUSED)

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def run_reducer(self, allowlist: str) -> int:
        allow = self.root / "allow.txt"
        allow.write_text(allowlist)
        argv = reducer.sys.argv
        reducer.sys.argv = ["proto-allowlist.py", str(allow), str(self.protos)]
        try:
            with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
                return reducer.main()
        finally:
            reducer.sys.argv = argv

    def test_keeps_allowlisted_rpcs_and_reachable_types_only(self) -> None:
        self.assertEqual(self.run_reducer("ThingService.GetThing\n"), 0)
        services = (self.protos / "services.proto").read_text()
        msgs = (self.protos / "msgs.proto").read_text()

        self.assertIn("rpc GetThing", services)
        self.assertNotIn("DeleteThing", services)
        self.assertNotIn("AdminService", services)
        self.assertNotIn("//", services.replace('"/v1/', ""))
        self.assertNotIn("/*", services)

        for kept in ("message GetThingRequest", "message Thing", "message Part", "enum Kind"):
            self.assertIn(kept, msgs)
        for dropped in ("DeleteThingRequest", "BanRequest", "KeptByType"):
            self.assertNotIn(dropped, msgs)

    def test_drops_empty_files_and_unused_imports(self) -> None:
        self.assertEqual(self.run_reducer("ThingService.GetThing\n"), 0)
        services = (self.protos / "services.proto").read_text()
        self.assertFalse((self.protos / "unused.proto").exists())
        self.assertNotIn("unused.proto", services)
        self.assertNotIn("google/protobuf/empty.proto", services)
        self.assertIn("google/api/annotations.proto", services)

    def test_type_lines_keep_unreached_messages(self) -> None:
        self.assertEqual(self.run_reducer("ThingService.GetThing\ntype KeptByType\n"), 0)
        self.assertIn("message KeptByType", (self.protos / "msgs.proto").read_text())

    def test_missing_rpc_fails(self) -> None:
        self.assertEqual(self.run_reducer("ThingService.GetThing\nThingService.NoSuchRpc\n"), 1)

    def test_missing_type_fails(self) -> None:
        self.assertEqual(self.run_reducer("ThingService.GetThing\ntype NoSuchType\n"), 1)

    def test_bad_line_fails(self) -> None:
        with self.assertRaises(SystemExit):
            self.run_reducer("not a valid line\n")


if __name__ == "__main__":
    unittest.main()
