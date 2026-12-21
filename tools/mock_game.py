#!/usr/bin/env python3
"""A pretend game for development. All of its data is invented.

    pip install grpcio-tools
    python tools/mock_game.py [port]        passphrase: test-passphrase
"""
import pathlib, sys, tempfile, time
from concurrent import futures
import grpc
from grpc_tools import protoc

root = pathlib.Path(__file__).resolve().parent.parent
out = tempfile.mkdtemp()
protos = [str(p) for p in (root / "proto").rglob("*.proto")]
assert protoc.main(["", f"-I{root/'proto'}", f"--python_out={out}", f"--grpc_python_out={out}", *protos]) == 0
sys.path.insert(0, out)
from sc.game.telemetry.v1 import api_pb2 as api, api_pb2_grpc as svc, types_pb2 as t

STEP = 4  # seconds per scene
A18 = ["Stanton", "ArcCorp", "Area18"]
DAY = ["Stanton", "Crusader", "Daymar"]


def frame(n, el):
    r = api.TelemetryStreamResponse()
    r.header.sequence = n
    r.header.game_time_unix_ms = int(time.time() * 1000)
    scene = int(el / STEP) % 9
    first = el % STEP < 0.06
    r.game.state = [t.GAME_STATE_FRONT_END, t.GAME_STATE_LOADING][scene] if scene < 2 and el < 2 * STEP else t.GAME_STATE_IN_GAME
    if r.game.state != t.GAME_STATE_IN_GAME:
        return r
    r.game.game_mode = "SC_Default"
    d = r.game.debug
    d.fps, d.network.ping_ms, d.server.fps = 61.2, 48.3, 12.4
    s, v = r.actor.state, r.actor.vitals
    s.player_name, s.uec_balance = "TestPilot", 250000 + int(el) * 10
    for g, c in ((v.health, 100), (v.oxygen, 96), (v.hunger, 71), (v.thirst, 24)):
        g.current, g.max = c, 100
    v.heart_rate, v.gravity = 88, 1
    for name in A18 if scene <= 3 else DAY:
        s.location.hierarchy.add(id=name.lower(), display_name=name)
    s.location.jurisdiction.display_name = "Crusader Security" if scene > 3 else "ArcCorp"
    s.locomotion = t.ACTOR_LOCOMOTION_STATE_ON_FOOT
    s.tracked_contract.revision = 1
    if n % 40 == 1:
        s.tracked_contract.details.title = "Deliver some boxes"
    if scene in (3, 4, 5):
        s.locomotion, s.crew_role, s.seat_name = t.ACTOR_LOCOMOTION_STATE_SEATED, t.ACTOR_CREW_ROLE_PILOT, "Pilot Seat"
        x = r.vehicle.state
        x.name, x.type, x.health = "Drake Cutlass Black", t.VEHICLE_TYPE_SPACESHIP, 0.92
        x.shields.level = 0.8
        x.shields.faces.extend([0.9, 0.7])
        x.master_mode.mode = t.VEHICLE_MASTER_MODE_NAVIGATION
        i = x.flight.instruments
        i.speed, i.hydrogen_fuel, i.quantum_fuel, i.altitude = 212.4, 0.64, 0.41, 18342
        i.g_meter.current, i.g_meter.max = 2.3, 5.1
        x.quantum_travel.state = t.QUANTUM_TRAVEL_STATE_IDLE
        if scene == 4:
            i.speed = 1.6e8
            x.quantum_travel.state = t.QUANTUM_TRAVEL_STATE_TRAVELING
            x.quantum_travel.destination.display_name = "Daymar"
            x.quantum_travel.eta_seconds = STEP - el % STEP
    if scene == 6:
        s.locomotion = t.ACTOR_LOCOMOTION_STATE_EVA
    if scene == 7:
        v.health.current = 5
        if first:
            r.events.events.add(type=t.GameEvent.GAME_EVENT_TYPE_ACTOR_DOWNED)
    if scene == 8 and first:
        r.events.events.add(type=t.GameEvent.GAME_EVENT_TYPE_ACTOR_DEAD)
    if scene in (0, 2) and first:
        r.events.events.add(type=t.GameEvent.GAME_EVENT_TYPE_ACTOR_RESPAWN)
    return r


class Game(svc.GameTelemetryServiceServicer):
    def TelemetryStream(self, request, ctx):
        if dict(ctx.invocation_metadata()).get("authorization") != "Bearer test-passphrase":
            ctx.abort(grpc.StatusCode.UNAUTHENTICATED, "bad passphrase")
        start, n = time.time(), 0
        while ctx.is_active():
            n += 1
            yield frame(n, time.time() - start)
            time.sleep(0.05)


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 2942
    server = grpc.server(futures.ThreadPoolExecutor(4))
    svc.add_GameTelemetryServiceServicer_to_server(Game(), server)
    server.add_insecure_port(f"127.0.0.1:{port}")
    server.start()
    print(f"pretend game on 127.0.0.1:{port}", flush=True)
    server.wait_for_termination()
