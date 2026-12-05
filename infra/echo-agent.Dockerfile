FROM scratch
COPY echo-agent /echo-agent
EXPOSE 8080
ENTRYPOINT ["/echo-agent"]
