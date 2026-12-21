"""Terraform lifecycle checks for alert triage, called by integration.py."""
import copy
import json


def exercise_triage(work, tf, state, port):
    # More than one page, with nullable and explicitly empty selectors. None of
    # these entries belongs to Terraform and updates/destroy must preserve them.
    with state.lock:
        for index in range(101):
            key = f"unmanaged-{index}"
            state.triages[key] = {"uuid": key, "state": "monitor", "note": "fixture", "package_name": f"fixture-{index}"}
        original = copy.deepcopy(state.triages)

    header = {"terraform": {"required_providers": {"socket": {"source": "timothy-welsh-ramp-public/socket"}}},
              "provider": {"socket": {"base_url": f"http://127.0.0.1:{port}/v0"}}}
    (work / "main.tf").unlink()

    def config(updated=False, force=True, lookup=None):
        document = copy.deepcopy(header)
        document["resource"] = {"socket_alert_triage": {
            "scoped": {"organization": "test-org", "state": "ignore" if updated else "warn", "note": "updated reason" if updated else "initial reason",
                       "package_type": "npm", "package_namespace": "", "package_name": "fixture",
                       "package_version": None if updated else "1.*", "alert_type": "criticalCVE", "fix_available": "*" if updated else "available"},
            "broad": {"organization": "test-org", "state": "warn", "alert_type": "highCVE", "force": force},
        }}
        if lookup:
            document["data"] = {"socket_alert_triage": {"current": {"organization": "test-org", "id": lookup}}}
        (work / "main.tf.json").write_text(json.dumps(document))

    def resources():
        return {r["address"]: r["values"] for r in json.loads(tf("show", "-json"))["values"]["root_module"]["resources"]}

    config(force=False)
    tf("apply", "-auto-approve", "-no-color", expected=1)
    assert len(state.triages) == 102  # scoped creation succeeded; broad creation failed
    config()
    tf("apply", "-auto-approve", "-no-color")
    tf("plan", "-detailed-exitcode", "-no-color")
    values = resources()
    scoped_id = values["socket_alert_triage.scoped"]["id"]
    broad_id = values["socket_alert_triage.broad"]["id"]
    assert len(state.triages) == 103
    assert state.triages[scoped_id]["package_namespace"] == ""
    print("PASS: triage creation discovers UUID across pages; broad writes require explicit force")

    config(force=False)
    event_count = len(state.events)
    tf("apply", "-auto-approve", "-no-color")
    assert all(method == "GET" for method, _, _ in state.events[event_count:])
    print("PASS: changing only the local force control issues no triage writes")

    config(updated=True, lookup=scoped_id)
    tf("apply", "-auto-approve", "-no-color")
    event_count = len(state.events)
    tf("plan", "-detailed-exitcode", "-no-color")
    assert all(method == "GET" for method, _, _ in state.events[event_count:])
    assert resources()["socket_alert_triage.scoped"]["id"] == scoped_id
    assert state.triages[scoped_id]["package_version"] is None
    assert state.triages[scoped_id]["state"] == "ignore"
    assert state.triages[scoped_id]["note"] == "updated reason"
    assert state.triages[scoped_id]["fix_available"] == "*"
    assert state.triages[broad_id]["state"] == "warn"
    assert all(state.triages[k] == v for k, v in original.items())
    print("PASS: triage update clears selectors, preserves UUID, and changes no unrelated rules")

    config(updated=True, force=False, lookup=scoped_id)
    for name, identifier in (("scoped", scoped_id), ("broad", broad_id)):
        tf("state", "rm", f"socket_alert_triage.{name}")
        tf("import", "-no-color", f"socket_alert_triage.{name}", f"test-org/{identifier}")
    tf("plan", "-detailed-exitcode", "-no-color")
    # Import defaults force=false. The import and subsequent plan are GET-only.
    print("PASS: triage UUID import round-trips nullable filters and empty namespace")

    config(updated=True, lookup="missing")
    event_count = len(state.events)
    output = tf("plan", "-no-color", expected=1)
    assert "Unable to read alert triage" in output
    assert all(method == "GET" for method, _, _ in state.events[event_count:])
    config(updated=True)
    with state.lock:
        del state.triages[scoped_id]
    tf("plan", "-detailed-exitcode", "-no-color", expected=2)
    tf("apply", "-auto-approve", "-no-color")
    tf("plan", "-detailed-exitcode", "-no-color")
    tf("destroy", "-auto-approve", "-no-color")
    assert state.triages == original
    print("PASS: missing triage recreates, missing lookup fails, and destroy preserves unmanaged entries")

    # A data-source-only lifecycle never changes the remote organization.
    document = copy.deepcopy(header)
    document["data"] = {"socket_alert_triage": {"existing": {"organization": "test-org", "id": "unmanaged-100"}}}
    (work / "main.tf.json").write_text(json.dumps(document))
    event_count = len(state.events)
    tf("apply", "-auto-approve", "-no-color")
    tf("plan", "-detailed-exitcode", "-no-color")
    tf("destroy", "-auto-approve", "-no-color")
    assert all(method == "GET" for method, _, _ in state.events[event_count:])
    assert state.triages == original
    (work / "main.tf.json").unlink()
    with state.lock:
        state.triages.clear()
    print("PASS: triage data-source apply/plan/destroy uses GET only")
