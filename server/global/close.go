package global

func Close() {
	if Broker != nil {
		Broker.Close()
	}
	if Redis != nil {
		Redis.Close()
	}

}
