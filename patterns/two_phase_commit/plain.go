package main

// The arm without a protocol: the desk tells each office in turn and keeps nothing on disk.

// plainDesk tells the roads office to commit, and tells the parks office once the roads office has answered.
type plainDesk struct{ net Net }

func (d *plainDesk) start() { d.net.Send(deskNode, roadsNode, applyMsg{}) }

func (d *plainDesk) Receive(from string, msg any) {
	if _, ok := msg.(doneMsg); ok && from == roadsNode {
		d.net.Send(deskNode, parksNode, applyMsg{})
	}
}

// plainOffice commits as soon as it is told to and says so.
type plainOffice struct {
	name  string
	net   Net
	clock Clock
	mark  Marker
	disk  Disk
	out   *Outcome
}

func (o *plainOffice) Receive(_ string, msg any) {
	if _, ok := msg.(applyMsg); !ok {
		return
	}
	if err := put(o.disk, committed); err != nil {
		return // the node crashed: nothing was recorded
	}
	i := officeIndex(o.name)
	o.out.Final[i], o.out.DecidedAt[i] = committed, o.clock.Now()
	o.mark.Mark(o.name, "applied")
	o.net.Send(o.name, deskNode, doneMsg{})
}

func runPlain(net Net, clock Clock, mark Marker, disks Disks, out *Outcome) {
	d := &plainDesk{net: net}
	net.AddNode(deskNode, d)
	net.AddNode(roadsNode, &plainOffice{name: roadsNode, net: net, clock: clock, mark: mark, disk: disks.Roads, out: out})
	net.AddNode(parksNode, &plainOffice{name: parksNode, net: net, clock: clock, mark: mark, disk: disks.Parks, out: out})
	clock.After(deskNode, 1, d.start)
}
