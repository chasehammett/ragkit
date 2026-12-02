# Scheduling solver architecture

The solver turns a batch of unassigned work orders into proposed crew assignments.

## Pipeline

1. **Candidate generation**: for each job, crews with the required skill tags who are available in the dispatch window.
2. **Travel matrix**: drive times between job sites from the routing service, cached for 15 minutes.
3. **Optimization**: a constraint solver (OR-Tools CP-SAT) minimizes total travel time plus a penalty for overtime, subject to hard constraints: skills, windows, and no double booking.
4. **Explanation**: each proposal records why the chosen crew won, shown to dispatchers.

## Limits

Synchronous solves are capped at **30 seconds** and **500 jobs**; beyond either, the API returns BCN-1088. Larger batches go to the asynchronous solve endpoint (added in 5.5), which queues the job and calls back via webhook.

## Ownership

The Optimization team owns the solver. Pages for solver latency go to the Optimization on-call, not the Platform on-call.
